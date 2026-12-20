package crypto

import (
	"bytes"
	"errors"
	"testing"
)

func TestDEKGenerateWrapUnwrap(t *testing.T) {
	masterKey, err := GenerateMasterKey()
	if err != nil {
		t.Fatal(err)
	}

	dek, err := GenerateDEK()
	if err != nil {
		t.Fatal(err)
	}

	fileID := "file-001"
	formatVersion := uint16(1)

	ciphertext, nonce, err := WrapDEK(
		dek, masterKey, fileID, formatVersion,
	)
	if err != nil {
		t.Fatal(err)
	}

	unwrapped, err := UnwrapDEK(
		ciphertext,
		nonce,
		masterKey,
		fileID,
		formatVersion,
		DEKWrapVersion,
	)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(dek, unwrapped) {
		t.Fatal("unwrapped DEK does not match")
	}
}

func TestDEKRejectsWrongMasterKey(t *testing.T) {
	masterKey, _ := GenerateMasterKey()
	wrongKey, _ := GenerateMasterKey()
	dek, _ := GenerateDEK()

	ciphertext, nonce, err := WrapDEK(
		dek, masterKey, "file-001", 1,
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = UnwrapDEK(
		ciphertext, nonce, wrongKey,
		"file-001", 1, DEKWrapVersion,
	)
	if err == nil {
		t.Fatal("expected authentication failure")
	}
}

func TestDEKRejectsDifferentFileID(t *testing.T) {
	masterKey, _ := GenerateMasterKey()
	dek, _ := GenerateDEK()

	ciphertext, nonce, err := WrapDEK(
		dek, masterKey, "file-001", 1,
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = UnwrapDEK(
		ciphertext, nonce, masterKey,
		"file-002", 1, DEKWrapVersion,
	)
	if err == nil {
		t.Fatal("expected different File ID to be rejected")
	}
}

func TestDEKRejectsDifferentFormatVersion(t *testing.T) {
	masterKey, _ := GenerateMasterKey()
	dek, _ := GenerateDEK()

	ciphertext, nonce, err := WrapDEK(
		dek, masterKey, "file-001", 1,
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = UnwrapDEK(
		ciphertext, nonce, masterKey,
		"file-001", 2, DEKWrapVersion,
	)
	if err == nil {
		t.Fatal("expected different format version to be rejected")
	}
}

func TestDEKRejectsUnsupportedWrapVersion(t *testing.T) {
	_, err := UnwrapDEK(
		[]byte("ciphertext"),
		make([]byte, GCMNonceSize),
		make([]byte, KeySize),
		"file-001",
		1,
		99,
	)

	if !errors.Is(err, ErrUnsupportedDEKWrapVersion) {
		t.Fatalf("expected unsupported wrap version, got %v", err)
	}
}

func TestDEKRejectsInvalidInputs(t *testing.T) {
	masterKey, _ := GenerateMasterKey()
	dek, _ := GenerateDEK()

	tests := []struct {
		name    string
		fileID  string
		version uint16
		wantErr error
	}{
		{"empty file ID", "", 1, ErrInvalidFileID},
		{"invalid format version", "file-001", 0, ErrInvalidFormatVersion},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := WrapDEK(
				dek, masterKey, tt.fileID, tt.version,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("expected %v, got %v", tt.wantErr, err)
			}
		})
	}
}
