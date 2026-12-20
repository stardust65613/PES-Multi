package crypto

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	DEKSize               = AES256KeySize
	DEKWrapVersion uint16 = 1
)

var (
	ErrInvalidDEK                = errors.New("invalid Data Encryption Key")
	ErrInvalidFileID             = errors.New("invalid file ID")
	ErrInvalidFormatVersion      = errors.New("invalid encryption format version")
	ErrUnsupportedDEKWrapVersion = errors.New("unsupported DEK wrapping version")
)

// GenerateDEK creates a random 256-bit Data Encryption Key.
func GenerateDEK() ([]byte, error) {
	dek, err := RandomBytes(DEKSize)
	if err != nil {
		return nil, fmt.Errorf("generate DEK: %w", err)
	}

	return dek, nil
}

// buildDEKAAD binds a wrapped DEK to its file and encryption format.
func buildDEKAAD(fileID string, formatVersion uint16) ([]byte, error) {
	if fileID == "" || len(fileID) > 65535 {
		return nil, ErrInvalidFileID
	}

	if formatVersion == 0 {
		return nil, ErrInvalidFormatVersion
	}

	// Domain separation + wrapping version + format version
	// + length-prefixed File ID.
	aad := make([]byte, 0, 4+2+2+2+len(fileID))
	aad = append(aad, []byte("PESD")...)

	var version [2]byte

	binary.BigEndian.PutUint16(version[:], DEKWrapVersion)
	aad = append(aad, version[:]...)

	binary.BigEndian.PutUint16(version[:], formatVersion)
	aad = append(aad, version[:]...)

	binary.BigEndian.PutUint16(version[:], uint16(len(fileID)))
	aad = append(aad, version[:]...)
	aad = append(aad, []byte(fileID)...)

	return aad, nil
}

// WrapDEK encrypts a DEK using the Master Key.
// The ciphertext is bound to the specified File ID and format version.
func WrapDEK(
	dek []byte,
	masterKey []byte,
	fileID string,
	formatVersion uint16,
) (ciphertext []byte, nonce []byte, err error) {
	if len(dek) != DEKSize {
		return nil, nil, ErrInvalidDEK
	}

	if len(masterKey) != KeySize {
		return nil, nil, ErrInvalidMasterKey
	}

	aad, err := buildDEKAAD(fileID, formatVersion)
	if err != nil {
		return nil, nil, err
	}

	ciphertext, nonce, err = EncryptAESGCM(
		masterKey,
		dek,
		aad,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("wrap DEK: %w", err)
	}

	return ciphertext, nonce, nil
}

// UnwrapDEK decrypts and authenticates a wrapped DEK.
func UnwrapDEK(
	ciphertext []byte,
	nonce []byte,
	masterKey []byte,
	fileID string,
	formatVersion uint16,
	wrapVersion uint16,
) ([]byte, error) {
	if len(masterKey) != KeySize {
		return nil, ErrInvalidMasterKey
	}

	if wrapVersion != DEKWrapVersion {
		return nil, ErrUnsupportedDEKWrapVersion
	}

	aad, err := buildDEKAAD(fileID, formatVersion)
	if err != nil {
		return nil, err
	}

	dek, err := DecryptAESGCM(
		masterKey,
		ciphertext,
		nonce,
		aad,
	)
	if err != nil {
		return nil, fmt.Errorf("unwrap DEK: %w", err)
	}

	if len(dek) != DEKSize {
		return nil, ErrInvalidDEK
	}

	return dek, nil
}
