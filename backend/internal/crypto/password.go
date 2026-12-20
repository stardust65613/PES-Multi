package crypto

import (
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"
)

var (
	ErrInvalidPassword = errors.New("invalid password")
	ErrInvalidHash     = errors.New("invalid password hash")
)

const PasswordHashLength = 32

// HashPassword creates an Argon2id password verifier.
// The caller must generate a dedicated password salt.
func HashPassword(
	password []byte,
	salt []byte,
	params Argon2Params,
) (string, error) {
	if len(password) == 0 {
		return "", ErrInvalidPassword
	}

	if len(salt) < SaltSize {
		return "", ErrInvalidKDFSalt
	}

	if err := validateArgon2Params(params); err != nil {
		return "", err
	}

	hash := argon2.IDKey(
		password,
		salt,
		params.Iterations,
		params.Memory,
		params.Parallelism,
		PasswordHashLength,
	)

	return base64.RawStdEncoding.EncodeToString(hash), nil
}

// VerifyPassword checks a password against its stored verifier.
func VerifyPassword(
	password []byte,
	salt []byte,
	storedHash string,
	params Argon2Params,
) (bool, error) {
	if len(password) == 0 {
		return false, ErrInvalidPassword
	}

	if len(salt) < SaltSize {
		return false, ErrInvalidKDFSalt
	}

	if err := validateArgon2Params(params); err != nil {
		return false, err
	}

	expectedHash, err := base64.RawStdEncoding.DecodeString(storedHash)
	if err != nil || len(expectedHash) != PasswordHashLength {
		return false, ErrInvalidHash
	}

	actualHash := argon2.IDKey(
		password,
		salt,
		params.Iterations,
		params.Memory,
		params.Parallelism,
		PasswordHashLength,
	)

	if subtle.ConstantTimeCompare(actualHash, expectedHash) != 1 {
		return false, nil
	}

	return true, nil
}

// GeneratePasswordSalt creates a salt dedicated to password verification.
func GeneratePasswordSalt() ([]byte, error) {
	return GenerateSalt()
}

// Keep errors explicit for callers without exposing password details.
func ValidatePasswordHash(hash string) error {
	decoded, err := base64.RawStdEncoding.DecodeString(hash)
	if err != nil || len(decoded) != PasswordHashLength {
		return fmt.Errorf("%w: malformed hash", ErrInvalidHash)
	}

	return nil
}
