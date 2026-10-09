// Package importer reads knowledge out of archives — Breno's own export, an
// Obsidian or Markdown vault, a Notion export — and turns it into items the
// ingestion pipeline can take.
//
// It is the other half of internal/application/portability: what that package
// writes, this one reads. The two meet at the archive format documented in
// docs/api/export-format.md, which is why the round trip A → B is a test and
// not a hope. Everything else here reads the tools people actually migrate
// from, and normalises them into the same shape so that the dedupe, the
// ingestion, the report and the web UI have exactly one case to handle.
//
// Adapters never touch the database. They turn bytes into Items; service.go
// decides what those items become.
package importer

import (
	"fmt"
	"strings"
	"time"
)

// Format identifiers, as they arrive in a request and as they are reported
// back. `auto` is a request, never a result: the detector resolves it to one
// of the others (or fails saying what it saw).
const (
	FormatAuto     = "auto"
	FormatBreno    = "breno"
	FormatObsidian = "obsidian"
	FormatNotion   = "notion"
)

// Item is one item an adapter found, in a shape with no memory of where it came
// from. A note in a vault, a page in a Notion export and an item in a Breno
// archive all become this, so everything downstream has one case to handle.
type Item struct {
	// SourceKey identifies the item within its source, stably, across imports.
	// Re-importing the same archive finds the same keys and updates what it
	// already created instead of duplicating it — that is the whole mechanism
	// behind "import it twice, get nothing new".
	SourceKey string

	// SourceWorkspaceID and SourceItemID are the parts of SourceKey when the
	// source was a Breno workspace (empty for a vault or a Notion export).
	// Kept separately because the dedupe index is on the pair.
	SourceWorkspaceID string
	SourceItemID      string

	Title            string
	Text             string
	SourceType       string
	OriginalFilename string
	MimeType         string
	SizeBytes        int64

	// CreatedAt/UpdatedAt are the item's own timestamps, not the import's. A
	// zero value means the source did not say, and the ingest uses now.
	CreatedAt time.Time
	UpdatedAt time.Time

	Tags        []string
	Collections []string
	// Visibility is "private" or "" (workspace default). A private item is
	// only ever created for the importing user — see service.go.
	Visibility  string
	Sensitivity string
	SpaceName   string
	OwnerEmail  string

	// Provenance is the read-only "where this came from" record of a synced
	// item. It is stored for display; connections are never re-linked.
	Provenance *Provenance

	// File is the item's original bytes, when it had any. It is re-ingested so
	// extraction and embeddings are regenerated in the target workspace.
	File *File

	// Versions are superseded texts, oldest first. A Breno archive carries
	// them; no other format does.
	Versions []Version

	// Links are the SourceKeys this item points at, resolved after every item
	// in the archive exists.
	Links []string
}

// Provenance is the informational origin of a synced item.
type Provenance struct {
	Provider        string     `json:"provider"`
	ConnectionName  string     `json:"connection_name"`
	URL             string     `json:"url"`
	Author          string     `json:"author"`
	ExternalID      string     `json:"external_id"`
	SourceCreatedAt *time.Time `json:"source_created_at,omitempty"`
	SourceUpdatedAt *time.Time `json:"source_updated_at,omitempty"`
}

// File is an item's original bytes and what to call them.
type File struct {
	Name     string
	MimeType string
	Bytes    []byte
}

// Version is a superseded text of an item.
type Version struct {
	Number        int
	CreatedAt     time.Time
	EditedByEmail string
	Text          string
}

// WorkspaceRef names the workspace an archive came from, when it says.
type WorkspaceRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Archive is one parsed input: the items an adapter read, plus the
// workspace-level material only a Breno archive carries.
type Archive struct {
	Format          string
	SourceWorkspace WorkspaceRef
	Items           []Item

	// The workspace-level JSONL members, verbatim. They are re-created in the
	// target workspace by the memory and decision stores, not by the item path.
	Memory        []byte
	Decisions     []byte
	Entities      []byte
	Relationships []byte

	// Warnings are things that were readable but could not be taken whole —
	// an unmapped owner, a sensitivity label the importer may not set. They
	// ride back in the job report rather than failing the import.
	Warnings []string
}

// warn appends a warning, prefixed with the item it concerns.
func (a *Archive) warn(title, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if title != "" {
		msg = fmt.Sprintf("%s: %s", title, msg)
	}
	a.Warnings = append(a.Warnings, msg)
}

// Limits on untrusted input. An import is an upload from outside, so every
// dimension it can grow in is bounded here rather than discovered in
// production.
const (
	// MaxArchiveBytes caps the uploaded archive.
	MaxArchiveBytes = 1 << 30 // 1 GiB
	// MaxMemberBytes caps one file inside it. A vault can hold a video; the
	// importer skips it with a warning rather than failing the whole import.
	MaxMemberBytes = 64 << 20 // 64 MiB
	// MaxMembers caps the number of entries, which is what a zip bomb grows.
	MaxMembers = 50000
	// MaxItemTextBytes caps one item's text. Larger is truncated with a
	// warning — an import that produces one unusable item must not lose the
	// other ten thousand.
	MaxItemTextBytes = 8 << 20 // 8 MiB
	// MaxUncompressedBytes caps the total, so a small archive cannot expand
	// without limit.
	MaxUncompressedBytes = 4 << 30 // 4 GiB
)

// normaliseTitle turns a filename or a heading into a title that is not empty.
func normaliseTitle(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "Untitled"
	}
	return s
}

// clipText enforces MaxItemTextBytes, reporting whether it had to.
func clipText(s string) (string, bool) {
	if len(s) <= MaxItemTextBytes {
		return s, false
	}
	// Cut on a rune boundary so the stored text stays valid UTF-8.
	cut := MaxItemTextBytes
	for cut > 0 && !utf8Start(s[cut]) {
		cut--
	}
	return s[:cut], true
}

// utf8Start reports whether b begins a UTF-8 sequence.
func utf8Start(b byte) bool { return b&0xC0 != 0x80 }

// dedupeStrings drops empties and duplicates, keeping order. Every list that
// comes out of an archive goes through it: a vault with "#idea #idea" in a note
// and in its front matter must produce one tag, not two.
func dedupeStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// DefaultSensitivity is the label an item gets when nothing said otherwise.
// It matches the read rule: an empty label is read as "internal"
// (access.SensitivityPredicate), so that is what it is stored as — the column
// is NOT NULL with a CHECK, and "" is not one of its values.
const DefaultSensitivity = "internal"

// SensitivityLadder is every label, lowest first. migration 070's CHECK allows
// exactly these four.
var SensitivityLadder = []string{"public", "internal", "confidential", "restricted"}

// NormaliseSensitivity maps a label from an archive onto one this build knows.
// An unknown label becomes the default rather than being stored verbatim: a
// label nothing enforces reads as no label at all, and the CHECK would reject
// it anyway.
func NormaliseSensitivity(label string) string {
	l := strings.ToLower(strings.TrimSpace(label))
	for _, known := range SensitivityLadder {
		if l == known {
			return l
		}
	}
	return DefaultSensitivity
}

// SensitivityRank orders the labels, lowest first, so a downgrade can name the
// highest one the caller may set. Unknown labels rank with the default.
func SensitivityRank(label string) int {
	l := NormaliseSensitivity(label)
	for i, known := range SensitivityLadder {
		if l == known {
			return i
		}
	}
	return 1
}
