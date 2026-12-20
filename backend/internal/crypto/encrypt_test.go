package crypto

import (
	"bytes"
	"errors"
	"testing"
)

func TestEncryptDecryptFileRoundTrip(t *testing.T) {
	dek, err := GenerateDEK()
	if err != nil {
		t.Fatal(err)
	}

	// Larger than 4 MiB to exercise multiple records.
	original := bytes.Repeat(
		[]byte("PES encrypted storage test "),
		200000,
	)

	var encrypted bytes.Buffer

	err = EncryptFile(
		bytes.NewReader(original),
		&encrypted,
		"file-001",
		dek,
	)
	if err != nil {
		t.Fatalf("EncryptFile failed: %v", err)
	}

	var decrypted bytes.Buffer

	err = DecryptFile(
		bytes.NewReader(encrypted.Bytes()),
		&decrypted,
		dek,
	)
	if err != nil {
		t.Fatalf("DecryptFile failed: %v", err)
	}

	if !bytes.Equal(original, decrypted.Bytes()) {
		t.Fatal("decrypted content does not match original")
	}
}

func TestEncryptDecryptEmptyFile(t *testing.T) {
	dek, err := GenerateDEK()
	if err != nil {
		t.Fatal(err)
	}

	var encrypted bytes.Buffer

	err = EncryptFile(
		bytes.NewReader(nil),
		&encrypted,
		"empty-file",
		dek,
	)
	if err != nil {
		t.Fatalf("EncryptFile failed: %v", err)
	}

	var decrypted bytes.Buffer

	err = DecryptFile(
		bytes.NewReader(encrypted.Bytes()),
		&decrypted,
		dek,
	)
	if err != nil {
		t.Fatalf("DecryptFile failed: %v", err)
	}

	if decrypted.Len() != 0 {
		t.Fatal("expected empty plaintext")
	}
}

func TestDecryptFileRejectsWrongDEK(t *testing.T) {
	dek, _ := GenerateDEK()
	wrongDEK, _ := GenerateDEK()

	var encrypted bytes.Buffer

	if err := EncryptFile(
		bytes.NewReader([]byte("secret content")),
		&encrypted,
		"file-001",
		dek,
	); err != nil {
		t.Fatal(err)
	}

	var decrypted bytes.Buffer

	err := DecryptFile(
		bytes.NewReader(encrypted.Bytes()),
		&decrypted,
		wrongDEK,
	)

	if !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed, got %v", err)
	}
}

func TestDecryptFileRejectsTamperedCiphertext(t *testing.T) {
	dek, _ := GenerateDEK()

	var encrypted bytes.Buffer

	if err := EncryptFile(
		bytes.NewReader([]byte("secret content")),
		&encrypted,
		"file-001",
		dek,
	); err != nil {
		t.Fatal(err)
	}

	data := append([]byte(nil), encrypted.Bytes()...)

	// Header length:
	// Magic(4) + Version(2) + FileIDLength(2)
	// + FileID + ChunkSize(4) + NoncePrefix(8).
	headerLength := 4 + 2 + 2 + len("file-001") + 4 + 8

	// Record header is 9 bytes.
	ciphertextOffset := headerLength + recordHeaderSize

	data[ciphertextOffset] ^= 0xff

	var decrypted bytes.Buffer

	err := DecryptFile(
		bytes.NewReader(data),
		&decrypted,
		dek,
	)

	if !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed, got %v", err)
	}
}

func TestDecryptFileRejectsMissingEOF(t *testing.T) {
	dek, _ := GenerateDEK()

	var encrypted bytes.Buffer

	if err := EncryptFile(
		bytes.NewReader([]byte("secret content")),
		&encrypted,
		"file-001",
		dek,
	); err != nil {
		t.Fatal(err)
	}

	data := encrypted.Bytes()

	// Remove the last byte of the authenticated EOF tag.
	truncated := data[:len(data)-1]

	var decrypted bytes.Buffer

	err := DecryptFile(
		bytes.NewReader(truncated),
		&decrypted,
		dek,
	)

	if err == nil {
		t.Fatal("expected an error for truncated EOF record")
	}
}

func TestDecryptFileRejectsTrailingData(t *testing.T) {
	dek, _ := GenerateDEK()

	var encrypted bytes.Buffer

	if err := EncryptFile(
		bytes.NewReader([]byte("secret content")),
		&encrypted,
		"file-001",
		dek,
	); err != nil {
		t.Fatal(err)
	}

	data := append([]byte(nil), encrypted.Bytes()...)
	data = append(data, 0x42)

	var decrypted bytes.Buffer

	err := DecryptFile(
		bytes.NewReader(data),
		&decrypted,
		dek,
	)

	if !errors.Is(err, ErrTrailingData) {
		t.Fatalf("expected ErrTrailingData, got %v", err)
	}
}

func TestEncryptFileRejectsInvalidDEK(t *testing.T) {
	var encrypted bytes.Buffer

	err := EncryptFile(
		bytes.NewReader([]byte("content")),
		&encrypted,
		"file-001",
		[]byte("short"),
	)

	if !errors.Is(err, ErrInvalidAEADKey) {
		t.Fatalf("expected ErrInvalidAEADKey, got %v", err)
	}
}

func TestEncryptFileRejectsEmptyFileID(t *testing.T) {
	dek, _ := GenerateDEK()

	var encrypted bytes.Buffer

	err := EncryptFile(
		bytes.NewReader([]byte("content")),
		&encrypted,
		"",
		dek,
	)

	if !errors.Is(err, ErrInvalidFileID) {
		t.Fatalf("expected ErrInvalidFileID, got %v", err)
	}
}
