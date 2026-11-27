package importer

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"

	"company-brain/api/internal/application/portability"
)

// ErrChecksumMismatch: an archive's contents do not match its own checksum
// file. The archive is refused whole — half an import of a tampered archive is
// worse than none.
var ErrChecksumMismatch = errors.New("archive checksum mismatch")

// Reader reads one archive. It is the only place the format adapters touch raw
// bytes, so the safety checks live here once instead of being re-derived — and
// got subtly different — by each adapter.
type Reader struct {
	zr  *zip.Reader
	idx map[string]*zip.File
	// warnings collects members that were skipped for being oversized or
	// path-hostile. They ride into the job report.
	warnings []string
}

// NewReader indexes an archive, refusing the shapes a small upload must not be
// allowed to become: too many members, or a declared expansion far beyond what
// was uploaded (the zip-bomb case).
func NewReader(ra io.ReaderAt, size int64) (*Reader, error) {
	if size > MaxArchiveBytes {
		return nil, fmt.Errorf("archive is %d bytes; the limit is %d", size, MaxArchiveBytes)
	}
	zr, err := zip.NewReader(ra, size)
	if err != nil {
		return nil, fmt.Errorf("read archive: %w", err)
	}
	if len(zr.File) > MaxMembers {
		return nil, fmt.Errorf("archive has %d entries; the limit is %d", len(zr.File), MaxMembers)
	}
	var declared uint64
	for _, f := range zr.File {
		declared += f.UncompressedSize64
	}
	if declared > MaxUncompressedBytes {
		return nil, fmt.Errorf("archive would expand to %d bytes; the limit is %d", declared, MaxUncompressedBytes)
	}

	r := &Reader{zr: zr, idx: make(map[string]*zip.File, len(zr.File))}
	for _, f := range zr.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if f.FileInfo().IsDir() {
			continue
		}
		clean, ok := safeMemberName(name)
		if !ok {
			r.warnings = append(r.warnings, fmt.Sprintf("skipped %q: unsafe path", f.Name))
			continue
		}
		if _, dup := r.idx[clean]; !dup {
			r.idx[clean] = f
		}
	}
	return r, nil
}

// Warnings are the members that were skipped while indexing.
func (r *Reader) Warnings() []string { return r.warnings }

// Member returns the entry at an archive path, using "/" separators.
func (r *Reader) Member(name string) (*zip.File, bool) {
	f, ok := r.idx[name]
	return f, ok
}

// Has reports whether the archive carries a member.
func (r *Reader) Has(name string) bool {
	_, ok := r.idx[name]
	return ok
}

// Names lists every readable member path, sorted.
func (r *Reader) Names() []string {
	out := make([]string, 0, len(r.idx))
	for n := range r.idx {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Under lists the members whose path begins with prefix (e.g. "markdown/"),
// sorted, so an adapter can walk one directory of the archive.
func (r *Reader) Under(prefix string) []string {
	var out []string
	for n := range r.idx {
		if strings.HasPrefix(n, prefix) {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// ReadAll returns one member's bytes, bounded by MaxMemberBytes.
func (r *Reader) ReadAll(name string) ([]byte, error) {
	f, ok := r.idx[name]
	if !ok {
		return nil, fmt.Errorf("archive has no member %q", name)
	}
	if f.UncompressedSize64 > MaxMemberBytes {
		return nil, fmt.Errorf("member %q is %d bytes; the limit is %d", name, f.UncompressedSize64, MaxMemberBytes)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", name, err)
	}
	defer rc.Close()
	// The declared size is a claim by the archive; the LimitReader is what
	// actually bounds the read.
	b, err := io.ReadAll(io.LimitReader(rc, MaxMemberBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	if len(b) > MaxMemberBytes {
		return nil, fmt.Errorf("member %q exceeds %d bytes", name, MaxMemberBytes)
	}
	return b, nil
}

// ReadString returns one member as text, reporting whether it had to be
// truncated to MaxItemTextBytes.
func (r *Reader) ReadString(name string) (string, bool, error) {
	b, err := r.ReadAll(name)
	if err != nil {
		return "", false, err
	}
	s, clipped := clipText(string(b))
	return s, clipped, nil
}

// VerifyChecksums checks the archive against its own checksums.sha256.
//
// Two things are checked, and both matter. Every listed path must hash to the
// digest listed — that is the bytes are the bytes. And every member other than
// the checksum file must be listed — that is nothing was added afterwards to
// ride along with a valid manifest. A Breno archive that fails either is
// refused with the offending path named.
func (r *Reader) VerifyChecksums() error {
	f, ok := r.idx[portability.ChecksumsName]
	if !ok {
		return fmt.Errorf("%w: the archive has no %s", ErrChecksumMismatch, portability.ChecksumsName)
	}
	declared, err := parseChecksums(f)
	if err != nil {
		return err
	}

	listed := make(map[string]struct{}, len(declared))
	for _, entry := range declared {
		listed[entry.path] = struct{}{}
		m, ok := r.idx[entry.path]
		if !ok {
			return fmt.Errorf("%w: %s lists %q, which the archive does not contain", ErrChecksumMismatch, portability.ChecksumsName, entry.path)
		}
		sum, err := hashMember(m)
		if err != nil {
			return err
		}
		if !strings.EqualFold(sum, entry.sum) {
			return fmt.Errorf("%w: %s does not match its recorded sha256", ErrChecksumMismatch, entry.path)
		}
	}

	for name := range r.idx {
		if name == portability.ChecksumsName {
			continue
		}
		if _, ok := listed[name]; !ok {
			return fmt.Errorf("%w: %s is not listed in %s", ErrChecksumMismatch, name, portability.ChecksumsName)
		}
	}
	return nil
}

type checksumEntry struct{ sum, path string }

// parseChecksums reads sha256sum(1) output: "<64-hex>  <path>". Lines that are
// blank or that start with '#' are ignored, and a path may be quoted.
func parseChecksums(f *zip.File) ([]checksumEntry, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", portability.ChecksumsName, err)
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", portability.ChecksumsName, err)
	}
	var out []checksumEntry
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.SplitN(line, " ", 2)
		if len(fields) != 2 {
			return nil, fmt.Errorf("%w: %s is not in sha256sum format", ErrChecksumMismatch, portability.ChecksumsName)
		}
		sum := strings.ToLower(strings.TrimSpace(fields[0]))
		if len(sum) != 64 {
			return nil, fmt.Errorf("%w: %s carries a bad digest %q", ErrChecksumMismatch, portability.ChecksumsName, sum)
		}
		if _, err := hex.DecodeString(sum); err != nil {
			return nil, fmt.Errorf("%w: %s carries a bad digest %q", ErrChecksumMismatch, portability.ChecksumsName, sum)
		}
		name := strings.TrimPrefix(strings.TrimSpace(fields[1]), "*")
		name = strings.Trim(name, `"`)
		if _, ok := safeMemberName(name); !ok {
			return nil, fmt.Errorf("%w: %s lists the unsafe path %q", ErrChecksumMismatch, portability.ChecksumsName, name)
		}
		out = append(out, checksumEntry{sum: sum, path: name})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: %s is empty", ErrChecksumMismatch, portability.ChecksumsName)
	}
	return out, nil
}

// hashMember streams one member through sha256.
func hashMember(f *zip.File) (string, error) {
	if f.UncompressedSize64 > MaxMemberBytes {
		return "", fmt.Errorf("member %q is %d bytes; the limit is %d", f.Name, f.UncompressedSize64, MaxMemberBytes)
	}
	rc, err := f.Open()
	if err != nil {
		return "", fmt.Errorf("open %s: %w", f.Name, err)
	}
	defer rc.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(rc, MaxMemberBytes+1))
	if err != nil {
		return "", fmt.Errorf("hash %s: %w", f.Name, err)
	}
	if n > MaxMemberBytes {
		return "", fmt.Errorf("member %q exceeds %d bytes", f.Name, MaxMemberBytes)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// safeMemberName reports whether an archive path is one this importer will
// address, and returns it cleaned. An untrusted archive is hostile by
// assumption (docs/api/export-format.md §5.1): absolute paths, drive letters,
// UNC prefixes and any ".." segment are refused rather than resolved.
func safeMemberName(name string) (string, bool) {
	n := strings.ReplaceAll(name, "\\", "/")
	if n == "" || strings.HasPrefix(n, "/") {
		return "", false
	}
	// "C:/x" and "//host/share" both survive the check above in spirit only —
	// reject a colon in the first segment outright.
	if i := strings.IndexByte(n, '/'); i > 0 && strings.ContainsRune(n[:i], ':') {
		return "", false
	}
	clean := path.Clean(n)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", false
	}
	for _, seg := range strings.Split(clean, "/") {
		if seg == ".." {
			return "", false
		}
	}
	return clean, true
}

// stripBOM removes a UTF-8 byte-order mark, which text editors on Windows add
// and which would otherwise become part of the first front-matter key.
func stripBOM(s string) string { return strings.TrimPrefix(s, "\ufeff") }

// parseInt parses a decimal integer, tolerating the empty string.
func parseInt(s string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	return n, err == nil
}
