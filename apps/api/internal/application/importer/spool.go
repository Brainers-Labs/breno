package importer

import (
	"fmt"
	"io"
	"os"
)

// Spool is an uploaded archive on local disk. The reader needs random access —
// a ZIP's central directory is at the end, and the checksum pass seeks back
// through the members — and neither an io.Reader from object storage nor a
// byte slice scaled to a vault is the right shape for that. A temp file is.
//
// It is also the isolation boundary: nothing here ever writes a member out to
// disk, so an archive carrying a path that escapes its own root has nowhere to
// escape to. Members are addressed by name and read into memory, bounded.
type Spool struct {
	f    *os.File
	size int64
}

// spoolToTemp copies r to a temp file, refusing more than MaxArchiveBytes.
func spoolToTemp(r io.Reader) (*Spool, error) {
	f, err := os.CreateTemp("", "breno-import-*")
	if err != nil {
		return nil, fmt.Errorf("create spool file: %w", err)
	}
	n, err := io.Copy(f, io.LimitReader(r, MaxArchiveBytes+1))
	if err != nil {
		f.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
		os.Remove(f.Name()) // #nosec G104 -- best-effort cleanup; the primary error is returned
		return nil, fmt.Errorf("spool upload: %w", err)
	}
	if n > MaxArchiveBytes {
		f.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
		os.Remove(f.Name()) // #nosec G104 -- best-effort cleanup; the primary error is returned
		return nil, fmt.Errorf("archive is larger than %d bytes", MaxArchiveBytes)
	}
	return &Spool{f: f, size: n}, nil
}

// File is the spool as an io.ReaderAt.
func (s *Spool) File() *os.File { return s.f }

// Size is the number of bytes spooled.
func (s *Spool) Size() int64 { return s.size }

// IsZip reports whether the spooled bytes begin with a ZIP header.
func (s *Spool) IsZip() bool {
	var head [4]byte
	if _, err := s.f.ReadAt(head[:], 0); err != nil {
		return false
	}
	return IsZip(head[:])
}

// Bytes reads the whole spool, for the paths that take a file rather than an
// archive. It is bounded by MaxArchiveBytes, which spooling already enforced.
func (s *Spool) Bytes() ([]byte, error) {
	buf := make([]byte, s.size)
	if _, err := s.f.ReadAt(buf, 0); err != nil && err != io.EOF {
		return nil, fmt.Errorf("read spool: %w", err)
	}
	return buf, nil
}

// Close removes the spool file.
func (s *Spool) Close() error {
	name := s.f.Name()
	err := s.f.Close()
	if rmErr := os.Remove(name); rmErr != nil && !os.IsNotExist(rmErr) && err == nil {
		err = rmErr
	}
	return err
}
