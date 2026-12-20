package crypto

import (
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"
)

const (
	KDFAlgorithmArgon2id = "argon2id"

	DefaultArgon2Memory      uint32 = 64 * 1024
	DefaultArgon2Iterations  uint32 = 3
	DefaultArgon2Parallelism uint8  = 4
	DefaultArgon2KeyLength   uint32 = KeySize
)

var (
	ErrInvalidKDFSalt = errors.New(
		"argon2id salt must be at least 16 bytes",
	)

	ErrInvalidKDFParams = errors.New(
		"invalid argon2id parameters",
	)
)

// Argon2Params stores the parameters required to derive a key.
type Argon2Params struct {
	Memory      uint32
	Iterations  uint32
	Parallelism uint8
	KeyLength   uint32
}

// DefaultArgon2Params returns the initial PES parameters.
func DefaultArgon2Params() Argon2Params {
	return Argon2Params{
		Memory:      DefaultArgon2Memory,
		Iterations:  DefaultArgon2Iterations,
		Parallelism: DefaultArgon2Parallelism,
		KeyLength:   DefaultArgon2KeyLength,
	}
}

// DeriveKEK derives a Key Encryption Key using Argon2id.
//
// password: user password bytes
// salt: dedicated KEK derivation salt
// params: Argon2id parameters stored in vault_metadata
//
// Returns a 32-byte KEK.
func DeriveKEK(
	password []byte,
	salt []byte,
	params Argon2Params,
) ([]byte, error) {

	if len(password) == 0 {
		return nil, fmt.Errorf(
			"%w: empty password",
			ErrInvalidKDFParams,
		)
	}

	if len(salt) < SaltSize {
		return nil, ErrInvalidKDFSalt
	}

	if err := validateArgon2Params(params); err != nil {
		return nil, err
	}

	key := argon2.IDKey(
		password,
		salt,
		params.Iterations,
		params.Memory,
		params.Parallelism,
		params.KeyLength,
	)

	return key, nil
}

// validateArgon2Params prevents invalid or excessive KDF parameters.
func validateArgon2Params(params Argon2Params) error {
	if params.Parallelism == 0 ||
		params.Parallelism > 16 {
		return ErrInvalidKDFParams
	}

	if params.Memory < 8*uint32(params.Parallelism) ||
		params.Memory > 256*1024 {
		return ErrInvalidKDFParams
	}

	if params.Iterations == 0 ||
		params.Iterations > 10 {
		return ErrInvalidKDFParams
	}

	if params.KeyLength != KeySize {
		return ErrInvalidKDFParams
	}

	return nil
}
