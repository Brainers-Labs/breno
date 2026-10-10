package storage

import (
	"context"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"regexp"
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
//
// The user's filename contributes nothing but its extension, and only when
// that extension is plain ASCII alphanumerics — display names accept any
// Unicode (validators.SanitizeFilename), so this is the one place that keeps
// user text out of the storage path.
func GenerateDatedPath(filename, id string) string {
	now := time.Now()
	dir := fmt.Sprintf("%04d/%02d/%02d", now.Year(), now.Month(), now.Day())
	return path.Join(dir, id+SafeExtension(filename))
}

var safeExtRe = regexp.MustCompile(`^\.[a-z0-9]{1,10}$`)

// SafeExtension returns filename's lower-cased extension when it is 1–10
// ASCII letters/digits, and ".bin" otherwise.
func SafeExtension(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	if !safeExtRe.MatchString(ext) {
		return ".bin"
	}
	return ext
}
