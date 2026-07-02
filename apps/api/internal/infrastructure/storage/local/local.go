package local

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"company-brain/api/internal/infrastructure/storage"
)

type LocalStorage struct {
	basePath string
}

func NewLocalStorage(basePath string) storage.Storage {
	// Create directory if not exists
	_ = os.MkdirAll(basePath, 0755)
	return &LocalStorage{basePath: basePath}
}

func (s *LocalStorage) Save(ctx context.Context, relPath string, data io.Reader) (int64, error) {
	fullPath := filepath.Join(s.basePath, relPath)
	dir := filepath.Dir(fullPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return 0, fmt.Errorf("failed to create storage directories: %w", err)
	}

	file, err := os.Create(fullPath)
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
	fullPath := filepath.Join(s.basePath, relPath)
	file, err := os.Open(fullPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open storage file: %w", err)
	}
	return file, nil
}

func (s *LocalStorage) Delete(ctx context.Context, relPath string) error {
	fullPath := filepath.Join(s.basePath, relPath)
	if err := os.Remove(fullPath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to remove file from disk: %w", err)
	}
	return nil
}

func (s *LocalStorage) Exists(ctx context.Context, relPath string) (bool, error) {
	fullPath := filepath.Join(s.basePath, relPath)
	_, err := os.Stat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (s *LocalStorage) Stat(ctx context.Context, relPath string) (int64, error) {
	fullPath := filepath.Join(s.basePath, relPath)
	info, err := os.Stat(fullPath)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func (s *LocalStorage) GeneratePath(filename string) string {
	now := time.Now()
	dir := fmt.Sprintf("%04d/%02d/%02d", now.Year(), now.Month(), now.Day())
	
	// Secure uuid name while preserving original file extension
	id := uuid.New().String()
	ext := filepath.Ext(filename)
	if ext == "" {
		ext = ".bin"
	}
	
	return filepath.Join(dir, fmt.Sprintf("%s%s", id, strings.ToLower(ext)))
}
