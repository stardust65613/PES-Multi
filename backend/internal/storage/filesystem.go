package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/google/uuid"
)

var (
	ErrInvalidRoot       = errors.New("storage root is required")
	ErrInvalidStorageKey = errors.New("invalid storage key")
	ErrObjectNotFound    = errors.New("storage object not found")
	ErrInvalidReader     = errors.New("source reader is nil")
)

type Filesystem struct {
	root string
}

func NewFilesystem(root string) (*Filesystem, error) {
	if root == "" {
		return nil, ErrInvalidRoot
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve storage root: %w", err)
	}

	if err := os.MkdirAll(absRoot, 0700); err != nil {
		return nil, fmt.Errorf("create storage root: %w", err)
	}

	return &Filesystem{root: absRoot}, nil
}

func (s *Filesystem) Put(
	ctx context.Context,
	src io.Reader,
) (string, int64, error) {
	if src == nil {
		return "", 0, ErrInvalidReader
	}

	if err := ctx.Err(); err != nil {
		return "", 0, err
	}

	storageKey := uuid.NewString()
	targetPath := filepath.Join(s.root, storageKey)

	temp, err := os.CreateTemp(s.root, ".upload-*")
	if err != nil {
		return "", 0, fmt.Errorf("create temporary object: %w", err)
	}

	tempPath := temp.Name()
	defer os.Remove(tempPath)

	if err := temp.Chmod(0600); err != nil {
		temp.Close()
		return "", 0, fmt.Errorf("set temporary object permissions: %w", err)
	}

	size, copyErr := io.Copy(temp, contextReader{
		ctx: ctx,
		r:   src,
	})

	if copyErr != nil {
		temp.Close()
		return "", 0, fmt.Errorf("write object: %w", copyErr)
	}

	if err := ctx.Err(); err != nil {
		temp.Close()
		return "", 0, err
	}

	if err := temp.Sync(); err != nil {
		temp.Close()
		return "", 0, fmt.Errorf("sync object: %w", err)
	}

	if err := temp.Close(); err != nil {
		return "", 0, fmt.Errorf("close temporary object: %w", err)
	}

	// Publish atomically without overwriting an existing object.
	if err := os.Link(tempPath, targetPath); err != nil {
		return "", 0, fmt.Errorf("publish object: %w", err)
	}

	if err := syncDirectory(s.root); err != nil {
		_ = os.Remove(targetPath)
		return "", 0, fmt.Errorf("sync storage directory: %w", err)
	}

	return storageKey, size, nil
}

func (s *Filesystem) Open(
	ctx context.Context,
	storageKey string,
) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if !validStorageKey(storageKey) {
		return nil, ErrInvalidStorageKey
	}

	file, err := os.Open(filepath.Join(s.root, storageKey))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrObjectNotFound
		}

		return nil, fmt.Errorf("open object: %w", err)
	}

	return file, nil
}

func (s *Filesystem) Delete(
	ctx context.Context,
	storageKey string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if !validStorageKey(storageKey) {
		return ErrInvalidStorageKey
	}

	err := os.Remove(filepath.Join(s.root, storageKey))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrObjectNotFound
		}

		return fmt.Errorf("delete object: %w", err)
	}

	if err := syncDirectory(s.root); err != nil {
		return fmt.Errorf("sync storage directory: %w", err)
	}

	return nil
}

func validStorageKey(key string) bool {
	id, err := uuid.Parse(key)
	return err == nil && id.String() == key
}

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()

	return dir.Sync()
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}

	return r.r.Read(p)
}
