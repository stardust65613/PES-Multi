package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestStorage(t *testing.T) *Filesystem {
	t.Helper()

	s, err := NewFilesystem(filepath.Join(t.TempDir(), "objects"))
	if err != nil {
		t.Fatal(err)
	}

	return s
}

func TestNewFilesystemRejectsEmptyRoot(t *testing.T) {
	_, err := NewFilesystem("")
	if !errors.Is(err, ErrInvalidRoot) {
		t.Fatalf("expected ErrInvalidRoot, got %v", err)
	}
}

func TestFilesystemPutAndOpen(t *testing.T) {
	s := newTestStorage(t)
	ctx := context.Background()

	plaintext := []byte("encrypted file content")

	key, size, err := s.Put(ctx, bytes.NewReader(plaintext))
	if err != nil {
		t.Fatal(err)
	}

	if size != int64(len(plaintext)) {
		t.Fatalf("expected size %d, got %d", len(plaintext), size)
	}

	if !validStorageKey(key) {
		t.Fatalf("invalid generated storage key: %s", key)
	}

	file, err := s.Open(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	actual, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(actual, plaintext) {
		t.Fatal("stored content does not match")
	}
}

func TestFilesystemPutEmptyObject(t *testing.T) {
	s := newTestStorage(t)

	key, size, err := s.Put(
		context.Background(),
		bytes.NewReader(nil),
	)
	if err != nil {
		t.Fatal(err)
	}

	if size != 0 {
		t.Fatalf("expected size 0, got %d", size)
	}

	file, err := s.Open(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	content, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}

	if len(content) != 0 {
		t.Fatal("expected empty object")
	}
}

func TestFilesystemDelete(t *testing.T) {
	s := newTestStorage(t)
	ctx := context.Background()

	key, _, err := s.Put(ctx, strings.NewReader("data"))
	if err != nil {
		t.Fatal(err)
	}

	if err := s.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}

	_, err = s.Open(ctx, key)
	if !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("expected ErrObjectNotFound, got %v", err)
	}
}

func TestFilesystemRejectsInvalidStorageKey(t *testing.T) {
	s := newTestStorage(t)

	tests := []string{
		"",
		"../secret",
		"/etc/passwd",
		"not-a-uuid",
	}

	for _, key := range tests {
		t.Run(key, func(t *testing.T) {
			_, err := s.Open(context.Background(), key)
			if !errors.Is(err, ErrInvalidStorageKey) {
				t.Fatalf("expected ErrInvalidStorageKey, got %v", err)
			}

			err = s.Delete(context.Background(), key)
			if !errors.Is(err, ErrInvalidStorageKey) {
				t.Fatalf("expected ErrInvalidStorageKey, got %v", err)
			}
		})
	}
}

func TestFilesystemRejectsMissingObject(t *testing.T) {
	s := newTestStorage(t)

	err := s.Delete(
		context.Background(),
		"00000000-0000-0000-0000-000000000000",
	)

	if !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("expected ErrObjectNotFound, got %v", err)
	}
}

func TestFilesystemPutRejectsCanceledContext(t *testing.T) {
	s := newTestStorage(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := s.Put(ctx, strings.NewReader("data"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestFilesystemObjectPermissions(t *testing.T) {
	s := newTestStorage(t)

	key, _, err := s.Put(
		context.Background(),
		strings.NewReader("secret"),
	)
	if err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(filepath.Join(s.root, key))
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm() != 0600 {
		t.Fatalf("expected permissions 0600, got %o", info.Mode().Perm())
	}
}
