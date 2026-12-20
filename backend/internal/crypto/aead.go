package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"fmt"
)

const (
	AES256KeySize = 32
	GCMNonceSize  = 12
)

var (
	ErrInvalidAEADKey   = errors.New("AES-256 key must be 32 bytes")
	ErrInvalidNonce     = errors.New("invalid AES-GCM nonce")
	ErrDecryptFailed    = errors.New("AES-GCM authentication failed")
	ErrInvalidPlaintext = errors.New("plaintext must not be empty")
)

// EncryptAESGCM encrypts plaintext using AES-256-GCM.
// Returns ciphertext and the randomly generated nonce.
func EncryptAESGCM(
	key []byte,
	plaintext []byte,
	additionalData []byte,
) ([]byte, []byte, error) {
	if len(key) != AES256KeySize {
		return nil, nil, ErrInvalidAEADKey
	}

	if len(plaintext) == 0 {
		return nil, nil, ErrInvalidPlaintext
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, fmt.Errorf("create AES cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, fmt.Errorf("create GCM: %w", err)
	}

	nonce, err := RandomBytes(gcm.NonceSize())
	if err != nil {
		return nil, nil, fmt.Errorf("generate GCM nonce: %w", err)
	}

	ciphertext := gcm.Seal(
		nil,
		nonce,
		plaintext,
		additionalData,
	)

	return ciphertext, nonce, nil
}

// DecryptAESGCM decrypts and authenticates AES-256-GCM ciphertext.
func DecryptAESGCM(
	key []byte,
	ciphertext []byte,
	nonce []byte,
	additionalData []byte,
) ([]byte, error) {
	if len(key) != AES256KeySize {
		return nil, ErrInvalidAEADKey
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create AES cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create GCM: %w", err)
	}

	if len(nonce) != gcm.NonceSize() {
		return nil, ErrInvalidNonce
	}

	plaintext, err := gcm.Open(
		nil,
		nonce,
		ciphertext,
		additionalData,
	)
	if err != nil {
		return nil, ErrDecryptFailed
	}

	return plaintext, nil
}
