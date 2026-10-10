package portability

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"time"
)

// Blob is one streamable member of the archive. Open is a factory rather than
// a reader so the archive can be written in a single pass while the caller
// still hashes each member on the way through; nothing here holds a whole
// workspace's text in memory.
type Blob struct {
	Path string
	// ItemID/IsFile let the writer route a member's hash back into the
	// manifest's sha256_text/sha256_file fields.
	ItemID string
	IsFile bool
	Open   func() (io.ReadCloser, error)
}

// Snapshot is a fully-collected export, ready to be streamed. The JSONL
// members are marshalled up front because they are metadata-scale and the
// archive needs their counts and hashes in the manifest.
type Snapshot struct {
	Bundle        *BundleV2
	Memory        []byte
	Decisions     []byte
	Entities      []byte
	Relationships []byte
	// Account is the marshalled account-data member, present only on a
	// "download my data" export.
	Account []byte
	Blobs   []Blob
}

// WriteArchive streams snap to w as a ZIP archive.
//
// Member order is deliberate and is documented in docs/api/export-format.md:
// the content members are written first, then bundle.json, then
// checksums.sha256. bundle.json carries the sha256 of every member, so it
// cannot precede them; checksums.sha256 then covers bundle.json itself. A
// reader is free to ignore the order — ZIP entries are addressable by name —
// but the order is what makes a single streaming pass possible.
func WriteArchive(ctx context.Context, w io.Writer, snap *Snapshot) error {
	if snap == nil || snap.Bundle == nil {
		return fmt.Errorf("portability: nothing to write")
	}
	zw := zip.NewWriter(w)
	// One fixed timestamp for every member: the archive's own export time. A
	// per-member clock reading would make two exports of identical content
	// differ for no reason.
	when := snap.Bundle.ExportedAt
	if when.IsZero() {
		when = time.Now().UTC()
	}

	// path -> sha256, for checksums.sha256. Also the source of files[].
	sums := make(map[string]string, len(snap.Blobs)+5)

	for i := range snap.Blobs {
		if err := ctx.Err(); err != nil {
			return err
		}
		b := &snap.Blobs[i]
		sum, n, err := writeMember(zw, b.Path, when, b.Open)
		if err != nil {
			return fmt.Errorf("write %s: %w", b.Path, err)
		}
		sums[b.Path] = sum
		snap.Bundle.Files = append(snap.Bundle.Files, FileEntry{Path: b.Path, SHA256: sum, Bytes: n})
		if err := routeHash(snap.Bundle, b, sum); err != nil {
			return err
		}
	}

	// The JSONL members. Each was marshalled by the collector; hash the exact
	// bytes that are written.
	for _, m := range []struct {
		path string
		data []byte
	}{
		{MemoryFile, snap.Memory},
		{DecisionsFile, snap.Decisions},
		{EntitiesFile, snap.Entities},
		{RelationshipsFile, snap.Relationships},
	} {
		sum, err := writeBytes(zw, m.path, when, m.data)
		if err != nil {
			return fmt.Errorf("write %s: %w", m.path, err)
		}
		sums[m.path] = sum
		snap.Bundle.Files = append(snap.Bundle.Files, FileEntry{Path: m.path, SHA256: sum, Bytes: int64(len(m.data))})
	}

	// The account member, when this is a data export. Written before the
	// manifest so its hash can be listed like any other member.
	if snap.Account != nil {
		sum, err := writeBytes(zw, AccountFile, when, snap.Account)
		if err != nil {
			return fmt.Errorf("write %s: %w", AccountFile, err)
		}
		sums[AccountFile] = sum
		snap.Bundle.Files = append(snap.Bundle.Files, FileEntry{Path: AccountFile, SHA256: sum, Bytes: int64(len(snap.Account))})
		snap.Bundle.AccountPath = AccountFile
	}

	// The manifest, now that every hash it reports is known. bundle.json is
	// deliberately absent from its own files[]: listing it would mean hashing
	// a document that contains the hash being computed. files[] therefore
	// covers the content members, and checksums.sha256 below covers
	// bundle.json too — which is what makes the archive verifiable end to end.
	bundleBytes, err := json.MarshalIndent(snap.Bundle, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal bundle: %w", err)
	}
	bundleBytes = append(bundleBytes, '\n')
	bundleSum, err := writeBytes(zw, BundleName, when, bundleBytes)
	if err != nil {
		return fmt.Errorf("write %s: %w", BundleName, err)
	}
	sums[BundleName] = bundleSum

	// And finally the checksum file, covering every member above including
	// the manifest.
	if err := writeBytesNoSum(zw, ChecksumsName, when, checksumFile(sums)); err != nil {
		return fmt.Errorf("write %s: %w", ChecksumsName, err)
	}

	if err := zw.Close(); err != nil {
		return fmt.Errorf("close archive: %w", err)
	}
	return nil
}

// routeHash records a member's hash on the item it belongs to.
func routeHash(b *BundleV2, blob *Blob, sum string) error {
	if blob.ItemID == "" {
		return nil
	}
	for i := range b.Items {
		if b.Items[i].ID != blob.ItemID {
			continue
		}
		if blob.IsFile {
			b.Items[i].SHA256File = sum
		} else {
			b.Items[i].SHA256Text = sum
		}
		return nil
	}
	return fmt.Errorf("archive member %s names unknown item %s", blob.Path, blob.ItemID)
}

// writeMember streams one opened member into the archive, returning its
// sha256 and size.
func writeMember(zw *zip.Writer, path string, when time.Time, open func() (io.ReadCloser, error)) (string, int64, error) {
	rc, err := open()
	if err != nil {
		return "", 0, err
	}
	defer rc.Close()
	return writeStream(zw, path, when, rc)
}

// writeBytes writes an in-memory member and returns its sha256.
func writeBytes(zw *zip.Writer, path string, when time.Time, data []byte) (string, error) {
	sum, _, err := writeStream(zw, path, when, bytes.NewReader(data))
	return sum, err
}

// writeBytesNoSum writes an in-memory member whose hash is not needed.
func writeBytesNoSum(zw *zip.Writer, path string, when time.Time, data []byte) error {
	_, _, err := writeStream(zw, path, when, bytes.NewReader(data))
	return err
}

// writeStream copies r into a new archive member while hashing it, so the
// content is read exactly once no matter how large it is.
func writeStream(zw *zip.Writer, path string, when time.Time, r io.Reader) (string, int64, error) {
	h := zip.FileHeader{Name: path, Method: zip.Deflate, Modified: when}
	w, err := zw.CreateHeader(&h)
	if err != nil {
		return "", 0, err
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, hash), r)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hash.Sum(nil)), n, nil
}

// checksumFile renders the sums as sha256sum(1) output, sorted by path so two
// archives of the same content carry the same checksum file.
func checksumFile(sums map[string]string) []byte {
	paths := make([]string, 0, len(sums))
	for p := range sums {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var b []byte
	for _, p := range paths {
		b = append(b, sums[p]...)
		b = append(b, ' ', ' ')
		b = append(b, p...)
		b = append(b, '\n')
	}
	return b
}

// MarshalJSONL encodes one JSON object per line, in slice order. An empty
// slice yields an empty file — "there were none", which the format
// distinguishes from "this export does not cover that".
func MarshalJSONL[T any](rows []T) ([]byte, error) {
	var buf []byte
	for i := range rows {
		line, err := json.Marshal(rows[i])
		if err != nil {
			return nil, err
		}
		buf = append(buf, line...)
		buf = append(buf, '\n')
	}
	return buf, nil
}
