package local

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"company-brain/api/internal/infrastructure/storage"
	"github.com/google/uuid"
)

type LocalStorage struct {
	basePath string
}

func NewLocalStorage(basePath string) storage.Storage {
	// Create directory if not exists
	_ = os.MkdirAll(basePath, 0755)
	return &LocalStorage{basePath: basePath}
}

// resolve maps a stored relative path to its location under basePath and
// refuses anything that could leave it (absolute paths, "..", Windows
// reserved names). Stored paths are generated server-side
// (storage.GenerateDatedPath), so a refusal here means a bug or tampering.
func (s *LocalStorage) resolve(relPath string) (string, error) {
	if !filepath.IsLocal(relPath) {
		return "", fmt.Errorf("refusing storage path outside the storage root: %q", relPath)
	}
	return filepath.Join(s.basePath, relPath), nil
}

func (s *LocalStorage) Save(ctx context.Context, relPath string, data io.Reader) (int64, error) {
	fullPath, err := s.resolve(relPath)
	if err != nil {
		return 0, err
	}
	dir := filepath.Dir(fullPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return 0, fmt.Errorf("failed to create storage directories: %w", err)
	}

	file, err := os.Create(fullPath) // #nosec G304 -- resolve() rejects non-local paths with filepath.IsLocal
	if err != nil {
		return 0, fmt.Errorf("failed to create storage file on disk: %w", err)
	}
	defer file.Close()

	written, err := io.Copy(file, data)
	if err != nil {
		return 0, fmt.Errorf("failed writing file stream to disk: %w", err)
	}

	return written, nil
}

func (s *LocalStorage) Get(ctx context.Context, relPath string) (io.ReadCloser, error) {
	fullPath, err := s.resolve(relPath)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(fullPath) // #nosec G304 -- resolve() rejects non-local paths with filepath.IsLocal
	if err != nil {
		return nil, fmt.Errorf("failed to open storage file: %w", err)
	}
	return file, nil
}

func (s *LocalStorage) Delete(ctx context.Context, relPath string) error {
	fullPath, err := s.resolve(relPath)
	if err != nil {
		return err
	}
	if err := os.Remove(fullPath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to remove file from disk: %w", err)
	}
	return nil
}

func (s *LocalStorage) Exists(ctx context.Context, relPath string) (bool, error) {
	fullPath, err := s.resolve(relPath)
	if err != nil {
		return false, err
	}
	_, err = os.Stat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (s *LocalStorage) Stat(ctx context.Context, relPath string) (int64, error) {
	fullPath, err := s.resolve(relPath)
	if err != nil {
		return 0, err
	}
	info, err := os.Stat(fullPath)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func (s *LocalStorage) GeneratePath(filename string) string {
	return storage.GenerateDatedPath(filename, uuid.New().String())
}
