package crypto

import (
	"errors"
	"fmt"
)

var ErrInvalidMasterKey = errors.New("invalid Master Key")

// GenerateMasterKey creates a random 256-bit Master Key.
func GenerateMasterKey() ([]byte, error) {
	key, err := RandomBytes(KeySize)
	if err != nil {
		return nil, fmt.Errorf("generate Master Key: %w", err)
	}

	return key, nil
}

// WrapMasterKey encrypts the Master Key using the KEK.
func WrapMasterKey(
	masterKey []byte,
	kek []byte,
) (ciphertext []byte, nonce []byte, err error) {
	if len(masterKey) != KeySize {
		return nil, nil, ErrInvalidMasterKey
	}

	if len(kek) != KeySize {
		return nil, nil, ErrInvalidAEADKey
	}

	ciphertext, nonce, err = EncryptAESGCM(
		kek,
		masterKey,
		[]byte("PES:MasterKey:v1"),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("wrap Master Key: %w", err)
	}

	return ciphertext, nonce, nil
}

// UnwrapMasterKey decrypts the wrapped Master Key using the KEK.
func UnwrapMasterKey(
	ciphertext []byte,
	nonce []byte,
	kek []byte,
) ([]byte, error) {
	if len(kek) != KeySize {
		return nil, ErrInvalidAEADKey
	}

	masterKey, err := DecryptAESGCM(
		kek,
		ciphertext,
		nonce,
		[]byte("PES:MasterKey:v1"),
	)
	if err != nil {
		return nil, fmt.Errorf("unwrap Master Key: %w", err)
	}

	if len(masterKey) != KeySize {
		return nil, ErrInvalidMasterKey
	}

	return masterKey, nil
}
