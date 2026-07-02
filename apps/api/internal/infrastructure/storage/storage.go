package storage

import (
	"context"
	"io"
)

type Storage interface {
	Save(ctx context.Context, path string, data io.Reader) (int64, error)
	Get(ctx context.Context, path string) (io.ReadCloser, error)
	Delete(ctx context.Context, path string) error
	Exists(ctx context.Context, path string) (bool, error)
	Stat(ctx context.Context, path string) (int64, error)
	GeneratePath(filename string) string
}
