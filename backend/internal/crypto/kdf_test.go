package crypto

import (
	"bytes"
	"errors"
	"testing"
)

func testArgon2Params() Argon2Params {
	return Argon2Params{
		Memory:      8 * 1024,
		Iterations:  1,
		Parallelism: 1,
		KeyLength:   KeySize,
	}
}

func TestDeriveKEK(t *testing.T) {
	password := []byte("test-password")
	salt := bytes.Repeat([]byte{0x42}, SaltSize)

	key, err := DeriveKEK(
		password,
		salt,
		testArgon2Params(),
	)

	if err != nil {
		t.Fatalf("DeriveKEK failed: %v", err)
	}

	if len(key) != KeySize {
		t.Fatalf(
			"expected key length %d, got %d",
			KeySize,
			len(key),
		)
	}
}

func TestDeriveKEKDeterministic(t *testing.T) {
	password := []byte("test-password")
	salt := bytes.Repeat([]byte{0x42}, SaltSize)
	params := testArgon2Params()

	first, err := DeriveKEK(password, salt, params)
	if err != nil {
		t.Fatalf("first derivation failed: %v", err)
	}

	second, err := DeriveKEK(password, salt, params)
	if err != nil {
		t.Fatalf("second derivation failed: %v", err)
	}

	if !bytes.Equal(first, second) {
		t.Fatal("same inputs should produce the same key")
	}
}

func TestDeriveKEKDifferentSalt(t *testing.T) {
	password := []byte("test-password")

	salt1 := bytes.Repeat([]byte{0x01}, SaltSize)
	salt2 := bytes.Repeat([]byte{0x02}, SaltSize)

	key1, err := DeriveKEK(password, salt1, testArgon2Params())
	if err != nil {
		t.Fatal(err)
	}

	key2, err := DeriveKEK(password, salt2, testArgon2Params())
	if err != nil {
		t.Fatal(err)
	}

	if bytes.Equal(key1, key2) {
		t.Fatal("different salts should produce different keys")
	}
}

func TestDeriveKEKInvalidInputs(t *testing.T) {
	validSalt := bytes.Repeat([]byte{1}, SaltSize)

	tests := []struct {
		name     string
		password []byte
		salt     []byte
		params   Argon2Params
		wantErr  error
	}{
		{
			name:     "empty password",
			password: nil,
			salt:     validSalt,
			params:   testArgon2Params(),
			wantErr:  ErrInvalidKDFParams,
		},
		{
			name:     "short salt",
			password: []byte("password"),
			salt:     []byte("short"),
			params:   testArgon2Params(),
			wantErr:  ErrInvalidKDFSalt,
		},
		{
			name:     "invalid memory",
			password: []byte("password"),
			salt:     validSalt,
			params: Argon2Params{
				Memory:      1,
				Iterations:  1,
				Parallelism: 1,
				KeyLength:   KeySize,
			},
			wantErr: ErrInvalidKDFParams,
		},
		{
			name:     "excessive memory",
			password: []byte("password"),
			salt:     validSalt,
			params: Argon2Params{
				Memory:      257 * 1024,
				Iterations:  1,
				Parallelism: 1,
				KeyLength:   KeySize,
			},
			wantErr: ErrInvalidKDFParams,
		},
		{
			name:     "invalid iterations",
			password: []byte("password"),
			salt:     validSalt,
			params: Argon2Params{
				Memory:      8 * 1024,
				Iterations:  0,
				Parallelism: 1,
				KeyLength:   KeySize,
			},
			wantErr: ErrInvalidKDFParams,
		},
		{
			name:     "invalid key length",
			password: []byte("password"),
			salt:     validSalt,
			params: Argon2Params{
				Memory:      8 * 1024,
				Iterations:  1,
				Parallelism: 1,
				KeyLength:   16,
			},
			wantErr: ErrInvalidKDFParams,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := DeriveKEK(
				tt.password,
				tt.salt,
				tt.params,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}
		})
	}
}

func TestDefaultArgon2Params(t *testing.T) {
	params := DefaultArgon2Params()

	if params.Memory != 64*1024 {
		t.Errorf("unexpected memory: %d", params.Memory)
	}

	if params.Iterations != 3 {
		t.Errorf("unexpected iterations: %d", params.Iterations)
	}

	if params.Parallelism != 4 {
		t.Errorf("unexpected parallelism: %d", params.Parallelism)
	}

	if params.KeyLength != KeySize {
		t.Errorf("unexpected key length: %d", params.KeyLength)
	}
}
