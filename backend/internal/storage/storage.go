package storage

import (
	"context"
	"io"
)

type ObjectStorage interface {
	Put(ctx context.Context, src io.Reader) (storageKey string, size int64, err error)
	Open(ctx context.Context, storageKey string) (io.ReadCloser, error)
	Delete(ctx context.Context, storageKey string) error
}
