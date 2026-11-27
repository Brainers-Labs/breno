package portability

import (
	"context"
	"io"
)

// InlineResult is what a caller that cannot receive a ZIP gets instead of one:
// the archive's manifest, with every text member inlined. It exists for MCP
// tool results, which are JSON text in a protocol message — a client there
// cannot be handed bytes.
//
// The manifest is the archive's, not a parallel one: WriteArchive produces it,
// so the hashes, counts and file list describe exactly the ZIP that would have
// been written. Only the packaging differs.
type InlineResult struct {
	Bundle *BundleV2 `json:"bundle"`
	// Text maps archive member path -> its full contents, for every member
	// that is text (Markdown items, their versions, the JSONL files).
	Text map[string]string `json:"text"`
	// Binary lists members that are original uploads. They are named but not
	// embedded: base64 in a tool result would be unreadable and enormous, and
	// the caller can fetch the file from the item itself.
	Binary []string `json:"binary_files"`
}

// MarshalInline renders snap for a JSON-only caller.
//
// The archive is streamed to io.Discard to fill in the manifest — every sha256
// the JSON reports is computed from the same bytes the archive would carry —
// and then the text members are read back for inlining. That second read is why
// this path is capped (MaxSyncItems): it is the small, interactive shape, and
// anything larger belongs in an export job.
func MarshalInline(ctx context.Context, snap *Snapshot) (*InlineResult, error) {
	if err := WriteArchive(ctx, io.Discard, snap); err != nil {
		return nil, err
	}
	res := &InlineResult{Bundle: snap.Bundle, Text: map[string]string{}, Binary: []string{}}
	for i := range snap.Blobs {
		b := &snap.Blobs[i]
		if b.IsFile {
			res.Binary = append(res.Binary, b.Path)
			continue
		}
		rc, err := b.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(rc)
		rc.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
		if err != nil {
			return nil, err
		}
		res.Text[b.Path] = string(data)
	}
	return res, nil
}
