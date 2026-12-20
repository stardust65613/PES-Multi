package crypto

import (
	"encoding/base32"
	"errors"
	"fmt"
	"strings"
)

var (
	ErrInvalidRecoveryKey = errors.New("invalid Recovery Key")
	ErrRecoveryFailed     = errors.New("Master Key recovery failed")
)

const RecoveryKeySize = 32

var recoveryEncoding = base32.StdEncoding.WithPadding(
	base32.NoPadding,
)

// GenerateRecoveryKey generates a random Recovery Key.
// The returned value should be displayed to the user only once.
func GenerateRecoveryKey() (string, error) {
	raw, err := RandomBytes(RecoveryKeySize)
	if err != nil {
		return "", fmt.Errorf("generate Recovery Key: %w", err)
	}

	return recoveryEncoding.EncodeToString(raw), nil
}

// deriveRecoveryKEK derives a 32-byte key from the Recovery Key.
func deriveRecoveryKEK(
	recoveryKey string,
	salt []byte,
	params Argon2Params,
) ([]byte, error) {
	normalized := strings.ToUpper(
		strings.TrimSpace(recoveryKey),
	)

	raw, err := recoveryEncoding.DecodeString(normalized)
	if err != nil || len(raw) != RecoveryKeySize {
		return nil, ErrInvalidRecoveryKey
	}

	kek, err := DeriveKEK(raw, salt, params)
	if err != nil {
		return nil, fmt.Errorf("derive recovery KEK: %w", err)
	}

	return kek, nil
}

// WrapMasterKeyForRecovery encrypts the Master Key using a recovery-derived key.
// Store ciphertext, nonce, and salt in vault_metadata.
func WrapMasterKeyForRecovery(
	masterKey []byte,
	recoveryKey string,
	params Argon2Params,
) (
	ciphertext []byte,
	nonce []byte,
	salt []byte,
	err error,
) {
	if len(masterKey) != KeySize {
		return nil, nil, nil, ErrInvalidMasterKey
	}

	salt, err = GenerateSalt()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("generate recovery salt: %w", err)
	}

	recoveryKEK, err := deriveRecoveryKEK(
		recoveryKey,
		salt,
		params,
	)
	if err != nil {
		return nil, nil, nil, err
	}

	ciphertext, nonce, err = EncryptAESGCM(
		recoveryKEK,
		masterKey,
		[]byte("PES:RecoveryMasterKey:v1"),
	)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("wrap Master Key for recovery: %w", err)
	}

	return ciphertext, nonce, salt, nil
}

// RecoverMasterKey restores the Master Key using the Recovery Key.
func RecoverMasterKey(
	ciphertext []byte,
	nonce []byte,
	salt []byte,
	recoveryKey string,
	params Argon2Params,
) ([]byte, error) {
	recoveryKEK, err := deriveRecoveryKEK(
		recoveryKey,
		salt,
		params,
	)
	if err != nil {
		return nil, ErrRecoveryFailed
	}

	masterKey, err := DecryptAESGCM(
		recoveryKEK,
		ciphertext,
		nonce,
		[]byte("PES:RecoveryMasterKey:v1"),
	)
	if err != nil {
		return nil, ErrRecoveryFailed
	}

	if len(masterKey) != KeySize {
		return nil, ErrRecoveryFailed
	}

	return masterKey, nil
}
