package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	recordHeaderSize = 1 + 4 + 4
	maxRecordIndex   = uint64(1<<32 - 1)
)

var (
	ErrMissingEOF       = errors.New("missing authenticated EOF record")
	ErrTrailingData     = errors.New("trailing data after EOF record")
	ErrRecordSequence   = errors.New("invalid record sequence")
	ErrRecordTruncated  = errors.New("truncated encrypted record")
	ErrRecordIndexLimit = errors.New("encrypted file exceeds record index limit")
)

// newFileGCM creates AES-256-GCM for file encryption.
func newFileGCM(dek []byte) (cipher.AEAD, error) {
	if len(dek) != AES256KeySize {
		return nil, ErrInvalidAEADKey
	}

	block, err := aes.NewCipher(dek)
	if err != nil {
		return nil, fmt.Errorf("create AES cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create GCM: %w", err)
	}

	return gcm, nil
}

// writeAll writes all bytes or returns an error.
func writeAll(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)

		if err != nil {
			return err
		}

		if n <= 0 {
			return io.ErrShortWrite
		}

		data = data[n:]
	}

	return nil
}

// writeRecord writes the record framing and ciphertext.
func writeRecord(
	dst io.Writer,
	recordType byte,
	index uint32,
	plaintextLength uint32,
	ciphertext []byte,
) error {
	var header [recordHeaderSize]byte

	header[0] = recordType
	binary.BigEndian.PutUint32(header[1:5], index)
	binary.BigEndian.PutUint32(header[5:9], plaintextLength)

	if err := writeAll(dst, header[:]); err != nil {
		return fmt.Errorf("write record header: %w", err)
	}

	if err := writeAll(dst, ciphertext); err != nil {
		return fmt.Errorf("write record ciphertext: %w", err)
	}

	return nil
}

// EncryptFile encrypts src into the PES v1 container format.
//
// The caller must provide a fresh random DEK for each file.
// The wrapped DEK and its metadata should be stored separately.
//
// The function does not close src or dst.
func EncryptFile(
	src io.Reader,
	dst io.Writer,
	fileID string,
	dek []byte,
) error {
	if src == nil || dst == nil {
		return errors.New("source and destination must not be nil")
	}

	gcm, err := newFileGCM(dek)
	if err != nil {
		return err
	}

	// Create and serialize the file header.
	fileHeader, err := NewFileHeader(fileID)
	if err != nil {
		return fmt.Errorf("create file header: %w", err)
	}

	headerBytes, err := fileHeader.MarshalBinary()
	if err != nil {
		return fmt.Errorf("marshal file header: %w", err)
	}

	if err := writeAll(dst, headerBytes); err != nil {
		return fmt.Errorf("write file header: %w", err)
	}

	buffer := make([]byte, int(fileHeader.ChunkSize))

	// Use uint64 internally to detect uint32 overflow.
	var nextIndex uint64

	for {
		n, readErr := io.ReadFull(src, buffer)

		if n > 0 {
			// Reserve the maximum uint32 index for the EOF record.
			if nextIndex >= maxRecordIndex {
				return ErrRecordIndexLimit
			}

			index := uint32(nextIndex)
			plaintext := buffer[:n]

			aad, err := BuildRecordAAD(
				headerBytes,
				RecordTypeData,
				index,
				uint32(n),
			)
			if err != nil {
				return fmt.Errorf("build data record AAD: %w", err)
			}

			nonce := BuildRecordNonce(
				fileHeader.NoncePrefix,
				index,
			)

			ciphertext := gcm.Seal(
				nil,
				nonce,
				plaintext,
				aad,
			)

			if err := writeRecord(
				dst,
				RecordTypeData,
				index,
				uint32(n),
				ciphertext,
			); err != nil {
				return fmt.Errorf("write data record %d: %w", index, err)
			}

			nextIndex++
		}

		if readErr == nil {
			continue
		}

		if errors.Is(readErr, io.EOF) ||
			errors.Is(readErr, io.ErrUnexpectedEOF) {
			break
		}

		return fmt.Errorf("read source file: %w", readErr)
	}

	// Write authenticated EOF record.
	// Its plaintext is empty, so ciphertext contains only the GCM tag.
	if nextIndex > maxRecordIndex {
		return ErrRecordIndexLimit
	}

	eofIndex := uint32(nextIndex)

	eofAAD, err := BuildRecordAAD(
		headerBytes,
		RecordTypeEOF,
		eofIndex,
		0,
	)
	if err != nil {
		return fmt.Errorf("build EOF AAD: %w", err)
	}

	eofNonce := BuildRecordNonce(
		fileHeader.NoncePrefix,
		eofIndex,
	)

	eofCiphertext := gcm.Seal(
		nil,
		eofNonce,
		[]byte{},
		eofAAD,
	)

	if len(eofCiphertext) != gcm.Overhead() {
		return errors.New("invalid EOF authentication tag")
	}

	if err := writeRecord(
		dst,
		RecordTypeEOF,
		eofIndex,
		0,
		eofCiphertext,
	); err != nil {
		return fmt.Errorf("write EOF record: %w", err)
	}

	return nil
}
