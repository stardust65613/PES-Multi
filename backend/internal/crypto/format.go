package crypto

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

const (
	// FileFormatMagic identifies a PES encrypted file.
	FileFormatMagic = "PESF"

	// CurrentFormatVersion is the file container format implemented here.
	CurrentFormatVersion uint16 = 1

	// DefaultChunkSize is the plaintext size of each full data chunk.
	DefaultChunkSize uint32 = 4 * 1024 * 1024

	// NoncePrefixSize is the random per-file part of a GCM nonce.
	NoncePrefixSize = 8

	// File IDs are normally UUIDs. The upper bound prevents oversized headers.
	MaxFileIDLength = 1024

	RecordTypeData byte = 0x01
	RecordTypeEOF  byte = 0xff
)

var (
	ErrInvalidFormatHeader      = errors.New("invalid encrypted file header")
	ErrUnsupportedFormatVersion = errors.New("unsupported encrypted file format version")
	ErrInvalidChunkSize         = errors.New("invalid encrypted file chunk size")
	ErrInvalidRecordType        = errors.New("invalid encrypted file record type")
	ErrInvalidRecordLength      = errors.New("invalid encrypted file record length")
)

// FileHeader describes the authenticated metadata at the beginning of a PES
// encrypted file. Header bytes must be included in every record's AAD.
type FileHeader struct {
	Version     uint16
	FileID      string
	ChunkSize   uint32
	NoncePrefix [NoncePrefixSize]byte
}

// NewFileHeader creates a version-1 header with a fresh nonce prefix.
func NewFileHeader(fileID string) (FileHeader, error) {
	if err := validateFileID(fileID); err != nil {
		return FileHeader{}, err
	}

	prefix, err := RandomBytes(NoncePrefixSize)
	if err != nil {
		return FileHeader{}, fmt.Errorf("generate file nonce prefix: %w", err)
	}

	var noncePrefix [NoncePrefixSize]byte
	copy(noncePrefix[:], prefix)

	return FileHeader{
		Version:     CurrentFormatVersion,
		FileID:      fileID,
		ChunkSize:   DefaultChunkSize,
		NoncePrefix: noncePrefix,
	}, nil
}

// MarshalBinary serializes the header using network (big-endian) byte order.
//
// Layout:
//
//	MAGIC[4] | VERSION[2] | FILE_ID_LENGTH[2] | FILE_ID[N]
//	| CHUNK_SIZE[4] | NONCE_PREFIX[8]
func (h FileHeader) MarshalBinary() ([]byte, error) {
	if h.Version != CurrentFormatVersion {
		return nil, ErrUnsupportedFormatVersion
	}
	if err := validateFileID(h.FileID); err != nil {
		return nil, err
	}
	if h.ChunkSize != DefaultChunkSize {
		return nil, ErrInvalidChunkSize
	}

	header := make([]byte, 0, 4+2+2+len(h.FileID)+4+NoncePrefixSize)
	header = append(header, []byte(FileFormatMagic)...)

	var u16 [2]byte
	binary.BigEndian.PutUint16(u16[:], h.Version)
	header = append(header, u16[:]...)

	binary.BigEndian.PutUint16(u16[:], uint16(len(h.FileID)))
	header = append(header, u16[:]...)
	header = append(header, []byte(h.FileID)...)

	var u32 [4]byte
	binary.BigEndian.PutUint32(u32[:], h.ChunkSize)
	header = append(header, u32[:]...)
	header = append(header, h.NoncePrefix[:]...)

	return header, nil
}

// ParseFileHeader reads and validates a header from r. It also returns the
// exact serialized bytes; callers must use those bytes as AAD rather than
// reserializing the parsed structure.
func ParseFileHeader(r io.Reader) (FileHeader, []byte, error) {
	var h FileHeader

	fixed := make([]byte, 8) // magic + version + file ID length
	if _, err := io.ReadFull(r, fixed); err != nil {
		return h, nil, fmt.Errorf("%w: read fixed header: %v", ErrInvalidFormatHeader, err)
	}

	if !bytes.Equal(fixed[:4], []byte(FileFormatMagic)) {
		return h, nil, fmt.Errorf("%w: bad magic bytes", ErrInvalidFormatHeader)
	}

	h.Version = binary.BigEndian.Uint16(fixed[4:6])
	if h.Version != CurrentFormatVersion {
		return h, nil, ErrUnsupportedFormatVersion
	}

	fileIDLength := binary.BigEndian.Uint16(fixed[6:8])
	if fileIDLength == 0 || fileIDLength > MaxFileIDLength {
		return h, nil, fmt.Errorf("%w: invalid File ID length", ErrInvalidFormatHeader)
	}

	fileID := make([]byte, int(fileIDLength))
	if _, err := io.ReadFull(r, fileID); err != nil {
		return h, nil, fmt.Errorf("%w: read File ID: %v", ErrInvalidFormatHeader, err)
	}
	h.FileID = string(fileID)

	tail := make([]byte, 4+NoncePrefixSize)
	if _, err := io.ReadFull(r, tail); err != nil {
		return h, nil, fmt.Errorf("%w: read header fields: %v", ErrInvalidFormatHeader, err)
	}

	h.ChunkSize = binary.BigEndian.Uint32(tail[:4])
	if h.ChunkSize != DefaultChunkSize {
		return h, nil, ErrInvalidChunkSize
	}
	copy(h.NoncePrefix[:], tail[4:])

	raw := make([]byte, 0, len(fixed)+len(fileID)+len(tail))
	raw = append(raw, fixed...)
	raw = append(raw, fileID...)
	raw = append(raw, tail...)

	return h, raw, nil
}

func validateFileID(fileID string) error {
	if len(fileID) == 0 || len(fileID) > MaxFileIDLength {
		return ErrInvalidFileID
	}

	if !utf8.ValidString(fileID) {
		return ErrInvalidFileID
	}

	return nil
}

// BuildRecordNonce returns the 96-bit GCM nonce for a record:
//
//	random per-file prefix[8] || record index[4, big-endian].
//
// A given DEK and nonce prefix must never be reused for another file.
func BuildRecordNonce(prefix [NoncePrefixSize]byte, index uint32) []byte {
	nonce := make([]byte, GCMNonceSize)
	copy(nonce[:NoncePrefixSize], prefix[:])
	binary.BigEndian.PutUint32(nonce[NoncePrefixSize:], index)
	return nonce
}

// BuildRecordAAD creates the additional authenticated data for a data or EOF
// record. headerBytes must be the exact bytes read from or written to disk.
//
// The EOF record is authenticated as a distinct final record. Data records
// have finalFlag=0; the EOF record has finalFlag=1.
func BuildRecordAAD(
	headerBytes []byte,
	recordType byte,
	index uint32,
	plaintextLength uint32,
) ([]byte, error) {
	var finalFlag byte

	switch recordType {
	case RecordTypeData:
		if plaintextLength == 0 || plaintextLength > DefaultChunkSize {
			return nil, ErrInvalidRecordLength
		}
	case RecordTypeEOF:
		if plaintextLength != 0 {
			return nil, ErrInvalidRecordLength
		}
		finalFlag = 1
	default:
		return nil, ErrInvalidRecordType
	}

	aad := make([]byte, 0, len("PES:record:v1")+len(headerBytes)+1+4+4+1)
	aad = append(aad, []byte("PES:record:v1")...)
	aad = append(aad, headerBytes...)
	aad = append(aad, recordType)

	var u32 [4]byte
	binary.BigEndian.PutUint32(u32[:], index)
	aad = append(aad, u32[:]...)
	binary.BigEndian.PutUint32(u32[:], plaintextLength)
	aad = append(aad, u32[:]...)
	aad = append(aad, finalFlag)

	return aad, nil
}
