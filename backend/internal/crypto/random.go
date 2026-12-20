package crypto

import (
	"crypto/rand"
	"errors"
	"io"
)

const (
	SaltSize = 16
	KeySize  = 32
)

var ErrInvalidRandomLength = errors.New(
	"random byte length must be positive",
)

// RandomBytes generates cryptographically secure random bytes.
func RandomBytes(length int) ([]byte, error) {
	if length <= 0 {
		return nil, ErrInvalidRandomLength
	}

	out := make([]byte, length)

	if _, err := io.ReadFull(rand.Reader, out); err != nil {
		return nil, err
	}

	return out, nil
}

// GenerateSalt generates a new 16-byte cryptographic salt.
func GenerateSalt() ([]byte, error) {
	return RandomBytes(SaltSize)
}
