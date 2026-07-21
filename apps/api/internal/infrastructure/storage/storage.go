package storage

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"
)

type Storage interface {
	Save(ctx context.Context, path string, data io.Reader) (int64, error)
	Get(ctx context.Context, path string) (io.ReadCloser, error)
	Delete(ctx context.Context, path string) error
	Exists(ctx context.Context, path string) (bool, error)
	Stat(ctx context.Context, path string) (int64, error)
	GeneratePath(filename string) string
}

// GenerateDatedPath builds the date-sharded, UUID-named relative path shared
// by every Storage implementation, so switching drivers (local disk, S3/R2)
// never changes what a stored path looks like to the rest of the app.
func GenerateDatedPath(filename, id string) string {
	now := time.Now()
	dir := fmt.Sprintf("%04d/%02d/%02d", now.Year(), now.Month(), now.Day())

	ext := filepath.Ext(filename)
	if ext == "" {
		ext = ".bin"
	}

	return filepath.Join(dir, fmt.Sprintf("%s%s", id, strings.ToLower(ext)))
}
