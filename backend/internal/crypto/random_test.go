package crypto

import (
	"bytes"
	"errors"
	"testing"
)

func TestRandomBytes(t *testing.T) {
	first, err := RandomBytes(32)
	if err != nil {
		t.Fatalf("RandomBytes failed: %v", err)
	}

	second, err := RandomBytes(32)
	if err != nil {
		t.Fatalf("RandomBytes failed: %v", err)
	}

	if len(first) != 32 {
		t.Fatalf("expected 32 bytes, got %d", len(first))
	}

	if len(second) != 32 {
		t.Fatalf("expected 32 bytes, got %d", len(second))
	}

	if bytes.Equal(first, second) {
		t.Fatal("generated values unexpectedly match")
	}
}

func TestRandomBytesInvalidLength(t *testing.T) {
	tests := []int{0, -1, -100}

	for _, length := range tests {
		_, err := RandomBytes(length)

		if !errors.Is(err, ErrInvalidRandomLength) {
			t.Errorf(
				"RandomBytes(%d): expected ErrInvalidRandomLength, got %v",
				length,
				err,
			)
		}
	}
}

func TestGenerateSalt(t *testing.T) {
	salt, err := GenerateSalt()
	if err != nil {
		t.Fatalf("GenerateSalt failed: %v", err)
	}

	if len(salt) != SaltSize {
		t.Fatalf(
			"expected salt length %d, got %d",
			SaltSize,
			len(salt),
		)
	}
}

func TestGenerateMasterKey(t *testing.T) {
	key, err := GenerateMasterKey()
	if err != nil {
		t.Fatalf("GenerateMasterKey failed: %v", err)
	}

	if len(key) != KeySize {
		t.Fatalf(
			"expected key length %d, got %d",
			KeySize,
			len(key),
		)
	}
}
