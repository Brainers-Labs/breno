package importer

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"testing"
)

// These are the helpers every test in the package uses. An archive is built the
// way a caller would hand one over — as bytes — and then read the way the
// service reads one, so the tests exercise the same path production does
// rather than a shortcut into the adapters.

// zipOf builds a ZIP from path → content, in sorted order so two calls with the
// same map produce the same bytes.
func zipOf(t *testing.T, members map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range sortedKeys(members) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		if _, err := w.Write(members[name]); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

// readerOf opens an archive the way the service does.
func readerOf(t *testing.T, data []byte) *Reader {
	t.Helper()
	r, err := NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	return r
}

// checksumFile renders the sha256sum-format body for a set of members.
func checksumFile(members map[string][]byte) []byte {
	var b strings.Builder
	for _, name := range sortedKeys(members) {
		if name == "checksums.sha256" {
			continue
		}
		sum := sha256.Sum256(members[name])
		fmt.Fprintf(&b, "%s  %s\n", hex.EncodeToString(sum[:]), name)
	}
	return []byte(b.String())
}

// zipWithChecksums builds an archive and a matching checksums.sha256, which is
// the shape every real Breno archive has.
func zipWithChecksums(t *testing.T, members map[string][]byte) []byte {
	t.Helper()
	all := make(map[string][]byte, len(members)+1)
	for k, v := range members {
		all[k] = v
	}
	all["checksums.sha256"] = checksumFile(members)
	return zipOf(t, all)
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// fileSetOf is a shorthand for the non-Breno adapters, which read a flat map.
func fileSetOf(members map[string][]byte) FileSet { return FileSet(members) }
