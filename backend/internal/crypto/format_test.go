package crypto

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

func testFileHeader(t *testing.T) FileHeader {
	t.Helper()

	header, err := NewFileHeader("file-001")
	if err != nil {
		t.Fatal(err)
	}
	return header
}

func TestFileHeaderMarshalParseRoundTrip(t *testing.T) {
	want := testFileHeader(t)

	encoded, err := want.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}

	got, raw, err := ParseFileHeader(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}

	if got != want {
		t.Fatalf("parsed header mismatch: got %#v, want %#v", got, want)
	}
	if !bytes.Equal(raw, encoded) {
		t.Fatal("parser did not preserve exact serialized header bytes")
	}
}

func TestParseFileHeaderRejectsInvalidMagic(t *testing.T) {
	header := testFileHeader(t)
	encoded, err := header.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	encoded[0] ^= 0xff

	_, _, err = ParseFileHeader(bytes.NewReader(encoded))
	if !errors.Is(err, ErrInvalidFormatHeader) {
		t.Fatalf("expected invalid header error, got %v", err)
	}
}

func TestParseFileHeaderRejectsUnsupportedVersion(t *testing.T) {
	header := testFileHeader(t)
	encoded, err := header.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	binary.BigEndian.PutUint16(encoded[4:6], CurrentFormatVersion+1)

	_, _, err = ParseFileHeader(bytes.NewReader(encoded))
	if !errors.Is(err, ErrUnsupportedFormatVersion) {
		t.Fatalf("expected unsupported version error, got %v", err)
	}
}

func TestParseFileHeaderRejectsTruncatedHeader(t *testing.T) {
	header := testFileHeader(t)
	encoded, err := header.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = ParseFileHeader(bytes.NewReader(encoded[:len(encoded)-1]))
	if !errors.Is(err, ErrInvalidFormatHeader) {
		t.Fatalf("expected invalid header error, got %v", err)
	}
}

func TestParseFileHeaderRejectsInvalidFileIDLength(t *testing.T) {
	header := testFileHeader(t)
	encoded, err := header.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	binary.BigEndian.PutUint16(encoded[6:8], 0)

	_, _, err = ParseFileHeader(bytes.NewReader(encoded))
	if !errors.Is(err, ErrInvalidFormatHeader) {
		t.Fatalf("expected invalid header error, got %v", err)
	}
}

func TestFileHeaderRejectsInvalidChunkSize(t *testing.T) {
	header := testFileHeader(t)
	header.ChunkSize = 1024

	_, err := header.MarshalBinary()
	if !errors.Is(err, ErrInvalidChunkSize) {
		t.Fatalf("expected invalid chunk size error, got %v", err)
	}
}

func TestBuildRecordNonce(t *testing.T) {
	var prefix [NoncePrefixSize]byte
	copy(prefix[:], []byte{1, 2, 3, 4, 5, 6, 7, 8})

	nonce0 := BuildRecordNonce(prefix, 0)
	nonce1 := BuildRecordNonce(prefix, 1)

	if len(nonce0) != GCMNonceSize || len(nonce1) != GCMNonceSize {
		t.Fatal("unexpected GCM nonce size")
	}
	if bytes.Equal(nonce0, nonce1) {
		t.Fatal("different record indices must produce different nonces")
	}
	if !bytes.Equal(nonce0[:NoncePrefixSize], prefix[:]) {
		t.Fatal("nonce does not contain the expected prefix")
	}
}

func TestBuildRecordAADBindsRecordMetadata(t *testing.T) {
	header := testFileHeader(t)
	headerBytes, err := header.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}

	base, err := BuildRecordAAD(headerBytes, RecordTypeData, 0, 100)
	if err != nil {
		t.Fatal(err)
	}

	changedIndex, _ := BuildRecordAAD(headerBytes, RecordTypeData, 1, 100)
	changedLength, _ := BuildRecordAAD(headerBytes, RecordTypeData, 0, 101)
	changedType, _ := BuildRecordAAD(headerBytes, RecordTypeEOF, 1, 0)

	if bytes.Equal(base, changedIndex) {
		t.Fatal("AAD must bind the record index")
	}
	if bytes.Equal(base, changedLength) {
		t.Fatal("AAD must bind the plaintext length")
	}
	if bytes.Equal(base, changedType) {
		t.Fatal("AAD must bind the record type/final marker")
	}
}

func TestBuildRecordAADRejectsInvalidRecords(t *testing.T) {
	header := testFileHeader(t)
	headerBytes, err := header.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		recordType byte
		length     uint32
		wantErr    error
	}{
		{"unknown record type", 0x10, 1, ErrInvalidRecordType},
		{"empty data chunk", RecordTypeData, 0, ErrInvalidRecordLength},
		{"oversized data chunk", RecordTypeData, DefaultChunkSize + 1, ErrInvalidRecordLength},
		{"EOF with plaintext", RecordTypeEOF, 1, ErrInvalidRecordLength},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := BuildRecordAAD(headerBytes, tt.recordType, 0, tt.length)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("expected %v, got %v", tt.wantErr, err)
			}
		})
	}
}
