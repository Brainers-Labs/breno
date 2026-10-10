package portability

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

// SchemaV2 is the manifest discriminator for the current export format.
// The spec is docs/api/export-format.md; this file is its code half and the
// two are changed together.
const SchemaV2 = "breno.export/v2"

// Scope values. Personal is any member's own knowledge; workspace is
// everything the caller may read, and is admins/owners only.
const (
	ScopePersonal  = "personal"
	ScopeWorkspace = "workspace"
)

// BundleV2 is bundle.json. Field order and names follow the spec exactly —
// a reader written against the document must not need this struct.
type BundleV2 struct {
	Schema            string       `json:"schema"`
	ExportedAt        time.Time    `json:"exported_at"`
	ExportedBy        PersonRef    `json:"exported_by"`
	Scope             string       `json:"scope"`
	Workspace         WorkspaceRef `json:"workspace"`
	Items             []ItemV2     `json:"items"`
	MemoryCount       int          `json:"memory_count"`
	DecisionCount     int          `json:"decision_count"`
	EntityCount       int          `json:"entity_count"`
	RelationshipCount int          `json:"relationship_count"`
	Files             []FileEntry  `json:"files"`
	// AccountPath names the member holding the exporting user's own account
	// data (profile, sign-in events, sessions, notifications). Set only on a
	// "download my data" export; absent otherwise, so an ordinary knowledge
	// export carries no account data at all.
	AccountPath string `json:"account_path,omitempty"`
}

// PersonRef is an id/name/email triple. Empty fields are meaningful: an
// anonymous or deleted author renders as "" rather than being omitted, so a
// reader can rely on the key existing.
type PersonRef struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
}

// IDNameRef is used where the spec carries a {id, name} pair and no email
// (workspace, space).
type IDNameRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// WorkspaceRef names the exporting workspace.
type WorkspaceRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ProvenanceV2 is the read-only "where this came from" record of a synced
// item. It is informational on import: connections are not re-linked.
type ProvenanceV2 struct {
	Provider        string     `json:"provider"`
	ConnectionName  string     `json:"connection_name"`
	URL             string     `json:"url"`
	Author          string     `json:"author"`
	ExternalID      string     `json:"external_id"`
	SourceCreatedAt *time.Time `json:"source_created_at,omitempty"`
	SourceUpdatedAt *time.Time `json:"source_updated_at,omitempty"`
}

// VersionV2 is a superseded text of an item, kept so a round trip preserves
// history rather than flattening it to the newest revision.
type VersionV2 struct {
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	EditedBy  PersonRef `json:"edited_by"`
	TextPath  string    `json:"text_path"`
	// Text is the superseded body itself. It is excluded from the manifest —
	// it is written to its own Markdown member, named by TextPath — but is
	// carried here so the collector can hand the bytes to the writer.
	Text string `json:"-"`
}

// ItemV2 is one knowledge item: metadata plus pointers at its text and, when
// it began life as a file, at the original bytes.
type ItemV2 struct {
	ID               string        `json:"id"`
	Title            string        `json:"title"`
	SourceType       string        `json:"source_type"`
	OriginalFilename string        `json:"original_filename"`
	MimeType         string        `json:"mime_type"`
	SizeBytes        int64         `json:"size_bytes"`
	CreatedAt        time.Time     `json:"created_at"`
	UpdatedAt        time.Time     `json:"updated_at"`
	CreatedBy        PersonRef     `json:"created_by"`
	Visibility       string        `json:"visibility"`
	Sensitivity      string        `json:"sensitivity"`
	Space            IDNameRef     `json:"space"`
	Tags             []string      `json:"tags"`
	Collections      []string      `json:"collections"`
	Provenance       *ProvenanceV2 `json:"provenance"`
	TextPath         string        `json:"text_path"`
	FilePath         string        `json:"file_path"`
	SHA256Text       string        `json:"sha256_text"`
	SHA256File       string        `json:"sha256_file"`
	Versions         []VersionV2   `json:"versions"`
}

// FileEntry is one file in the archive other than checksums.sha256 itself.
type FileEntry struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

// MemoryRecordV2, DecisionV2, EntityV2 and RelationshipV2 are the JSONL line
// shapes (docs/api/export-format.md §4).
type MemoryRecordV2 struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Value string `json:"value"`
	// Layer is the memory layer the record lives in (working, long_term,
	// organizational). It is carried so an import can put the record back where
	// it was: the three layers are read separately, and a round trip that
	// flattened them would move every record to one of them.
	Layer     string            `json:"layer"`
	Scope     string            `json:"scope"`
	Kind      string            `json:"kind"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
	CreatedBy PersonRef         `json:"created_by"`
	Versions  []MemoryVersionV2 `json:"versions"`
}

type MemoryVersionV2 struct {
	Version   int       `json:"version"`
	Value     string    `json:"value"`
	CreatedAt time.Time `json:"created_at"`
}

type DecisionV2 struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Status      string    `json:"status"`
	DecidedAt   time.Time `json:"decided_at"`
	DecidedBy   PersonRef `json:"decided_by"`
	Rationale   string    `json:"rationale"`
	DocumentIDs []string  `json:"document_ids"`
}

type EntityV2 struct {
	ID            string   `json:"id"`
	CanonicalName string   `json:"canonical_name"`
	Type          string   `json:"type"`
	Aliases       []string `json:"aliases"`
	Confidence    float64  `json:"confidence"`
	DocumentIDs   []string `json:"document_ids"`
}

type RelationshipV2 struct {
	ID           string     `json:"id"`
	FromEntityID string     `json:"from_entity_id"`
	ToEntityID   string     `json:"to_entity_id"`
	Type         string     `json:"type"`
	Confidence   float64    `json:"confidence"`
	ValidFrom    *time.Time `json:"valid_from,omitempty"`
	ValidTo      *time.Time `json:"valid_to,omitempty"`
	DocumentIDs  []string   `json:"document_ids"`
}

// --- archive path naming -------------------------------------------------

// Archive directories. Every one of these exists in every archive, even when
// empty (docs/api/export-format.md §1).
const (
	DirMarkdown  = "markdown"
	DirFiles     = "files"
	DirMemory    = "memory"
	DirDecisions = "decisions"
	DirGraph     = "graph"

	BundleName    = "bundle.json"
	ChecksumsName = "checksums.sha256"

	// AccountFile is the "download my data" member: the same profile,
	// authentication-event, session and notification data an admin DSR export
	// returns today (compliance.ExportUser), carried alongside the knowledge
	// rather than behind a separate admin-only endpoint.
	AccountFile = "account.json"

	MemoryFile        = DirMemory + "/records.jsonl"
	DecisionsFile     = DirDecisions + "/decisions.jsonl"
	EntitiesFile      = DirGraph + "/entities.jsonl"
	RelationshipsFile = DirGraph + "/relationships.jsonl"
)

// ID8 is the short id used in file names — the collision-breaker when two
// items share a title.
func ID8(id string) string {
	if len(id) >= 8 {
		return id[:8]
	}
	return id
}

// Slugify lower-cases a title and collapses every run of non-alphanumeric
// characters to a single "-". A title with nothing slug-worthy in it becomes
// "untitled", so the result is always a usable path segment.
func Slugify(title string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(title) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			prevDash = false
		default:
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > 60 {
		s = strings.Trim(s[:60], "-")
	}
	if s == "" {
		return "untitled"
	}
	return s
}

// MarkdownPath is the archive path of an item's current text.
func MarkdownPath(title, id string) string {
	return fmt.Sprintf("%s/%s--%s.md", DirMarkdown, Slugify(title), ID8(id))
}

// VersionPath is the archive path of a superseded version of an item's text.
func VersionPath(title, id string, version int) string {
	return fmt.Sprintf("%s/%s--%s.v%d.md", DirMarkdown, Slugify(title), ID8(id), version)
}

// FilePath is the archive path of an item's original uploaded bytes.
func FilePath(id, originalFilename string) string {
	return fmt.Sprintf("%s/%s/%s", DirFiles, id, SafeFilename(originalFilename))
}

// SafeFilename reduces a user-supplied filename to a single safe path
// segment. Path separators, "..", control characters and leading dots are
// removed, so an archive Breno writes can never contain a path that escapes
// its own root. Importers must still treat paths from an untrusted archive as
// hostile (docs/api/export-format.md §5.1) — this is the writer's half only.
func SafeFilename(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r == 0, r < 0x20, r == 0x7f:
			// drop control characters
		case r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' ||
			r == '"' || r == '<' || r == '>' || r == '|':
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimLeft(b.String(), ".")
	out = strings.TrimSpace(out)
	if out == "" {
		return "file"
	}
	if len(out) > 200 {
		// Keep the extension: it is what makes the file openable.
		ext := ""
		if i := strings.LastIndex(out, "."); i > 0 && len(out)-i <= 12 {
			ext = out[i:]
		}
		out = out[:200-len(ext)] + ext
	}
	return out
}

// ValidID reports whether s is a well-formed uuid — the shape every id in a
// manifest must have for the graph/version joins to be meaningful.
func ValidID(s string) bool {
	_, err := uuid.Parse(s)
	return err == nil
}
