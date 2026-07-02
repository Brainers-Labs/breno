package security

import (
	"context"
	"io"
)

type Scanner interface {
	Scan(ctx context.Context, r io.Reader) (bool, error)
}

type NoOpScanner struct{}

func NewNoOpScanner() Scanner {
	return &NoOpScanner{}
}

// Scan mock scans binary streams. Returns true if virus-free.
func (s *NoOpScanner) Scan(ctx context.Context, r io.Reader) (bool, error) {
	// No-Op: placeholder stub for future ClamAV socket scans integration
	return true, nil
}
