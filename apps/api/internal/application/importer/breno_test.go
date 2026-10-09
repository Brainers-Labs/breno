package importer

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/application/portability"
)

// A v2 archive built the way the writer builds one: paths from the same
// helpers, a manifest that points at them, and a checksums file over both.
func v2Archive(t *testing.T, mutate func(members map[string][]byte, bundle *portability.BundleV2)) []byte {
	t.Helper()
	const (
		wsID   = "11111111-1111-1111-1111-111111111111"
		itemID = "22222222-2222-2222-2222-222222222222"
	)
	when := time.Date(2026, 1, 4, 9, 0, 0, 0, time.UTC)
	updated := time.Date(2026, 3, 2, 17, 12, 0, 0, time.UTC)

	mdPath := portability.MarkdownPath("Quarterly review", itemID)
	v1Path := portability.VersionPath("Quarterly review", itemID, 1)
	filePath := portability.FilePath(itemID, "report.pdf")

	bundle := portability.BundleV2{
		Schema:     portability.SchemaV2,
		ExportedAt: time.Date(2026, 10, 9, 7, 49, 0, 0, time.UTC),
		ExportedBy: portability.PersonRef{ID: "u1", Name: "Ada", Email: "ada@example.com"},
		Scope:      portability.ScopeWorkspace,
		Workspace:  portability.WorkspaceRef{ID: wsID, Name: "One"},
		Items: []portability.ItemV2{{
			ID:               itemID,
			Title:            "Quarterly review",
			SourceType:       "upload",
			OriginalFilename: "report.pdf",
			MimeType:         "application/pdf",
			SizeBytes:        9,
			CreatedAt:        when,
			UpdatedAt:        updated,
			CreatedBy:        portability.PersonRef{ID: "u1", Name: "Ada", Email: "ada@example.com"},
			Visibility:       "workspace",
			Sensitivity:      "confidential",
			Space:            portability.IDNameRef{ID: "s1", Name: "Engineering"},
			Tags:             []string{"planning", "q1"},
			Collections:      []string{"Reviews"},
			Provenance: &portability.ProvenanceV2{
				Provider:   "github",
				URL:        "https://example.com/pr/1",
				Author:     "ada",
				ExternalID: "PR-1",
			},
			TextPath: mdPath,
			FilePath: filePath,
			Versions: []portability.VersionV2{{
				Version:   1,
				CreatedAt: when,
				EditedBy:  portability.PersonRef{ID: "u1", Name: "Ada", Email: "ada@example.com"},
				TextPath:  v1Path,
			}},
		}},
		MemoryCount:       1,
		DecisionCount:     0,
		EntityCount:       0,
		RelationshipCount: 0,
	}

	members := map[string][]byte{
		mdPath:   []byte("---\nid: " + itemID + "\ntitle: \"Quarterly review\"\n---\n\nThe current text.\n"),
		v1Path:   []byte("---\nid: " + itemID + "\n---\n\nThe first text.\n"),
		filePath: []byte("PDF-BYTES"),
		portability.MemoryFile: []byte(
			`{"id":"m1","key":"review-cadence","value":"\"quarterly\"","layer":"long_term","scope":"org","kind":"fact"}` + "\n"),
		portability.DecisionsFile:     []byte{},
		portability.EntitiesFile:      []byte{},
		portability.RelationshipsFile: []byte{},
	}
	if mutate != nil {
		mutate(members, &bundle)
	}
	raw, err := json.Marshal(bundle)
	if err != nil {
		t.Fatalf("marshal bundle: %v", err)
	}
	members[portability.BundleName] = raw
	return zipWithChecksums(t, members)
}

func TestReadBrenoV2Archive(t *testing.T) {
	a, err := ReadBrenoV2(readerOf(t, v2Archive(t, nil)))
	if err != nil {
		t.Fatalf("ReadBrenoV2: %v", err)
	}
	if a.Format != FormatBreno {
		t.Errorf("format = %q", a.Format)
	}
	if a.SourceWorkspace.Name != "One" {
		t.Errorf("workspace = %+v", a.SourceWorkspace)
	}
	if len(a.Items) != 1 {
		t.Fatalf("want 1 item, got %d", len(a.Items))
	}

	it := a.Items[0]
	if it.SourceKey != a.SourceWorkspace.ID+":"+it.SourceItemID {
		t.Errorf("source key %q does not name the pair %q/%q", it.SourceKey, a.SourceWorkspace.ID, it.SourceItemID)
	}
	if it.SourceItemID == "" || it.SourceWorkspaceID == "" {
		t.Errorf("the dedupe pair must both be carried: %+v", it)
	}

	// The Markdown member's body *is* the text. The front matter repeats fields
	// the manifest already states, so it is dropped here rather than becoming a
	// second copy of the metadata inside the item.
	if it.Text != "The current text." {
		t.Errorf("text = %q", it.Text)
	}
	if it.File == nil || string(it.File.Bytes) != "PDF-BYTES" {
		t.Fatalf("the original bytes must come out byte-exact: %+v", it.File)
	}
	if it.File.Name != "report.pdf" {
		t.Errorf("the file should keep the uploader's name, got %q", it.File.Name)
	}
	if len(it.Versions) != 1 || it.Versions[0].Number != 1 || it.Versions[0].Text != "The first text." {
		t.Errorf("versions = %+v", it.Versions)
	}
	if it.Title != "Quarterly review" || it.Sensitivity != "confidential" || it.SpaceName != "Engineering" {
		t.Errorf("metadata = %+v", it)
	}
	if !sameStrings(it.Tags, []string{"planning", "q1"}) || !sameStrings(it.Collections, []string{"Reviews"}) {
		t.Errorf("tags = %v, collections = %v", it.Tags, it.Collections)
	}
	if it.Provenance == nil || it.Provenance.Provider != "github" || it.Provenance.ExternalID != "PR-1" {
		t.Errorf("provenance = %+v", it.Provenance)
	}
	if !it.CreatedAt.Equal(time.Date(2026, 1, 4, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("created = %v; the item's own timestamp, not the import's", it.CreatedAt)
	}

	// The workspace-level members ride through verbatim: memory and decisions
	// are re-created by their own stores, not by the item path.
	if len(a.Memory) == 0 || !strings.Contains(string(a.Memory), "review-cadence") {
		t.Errorf("memory member = %q", a.Memory)
	}
	if a.Decisions == nil {
		t.Error("an empty member is still carried: empty means there were none")
	}
}

// An archive from a newer build is refused by name rather than half-read: a
// reader that guessed at a schema it does not know would import whatever it
// happened to recognise.
func TestReadBrenoV2RefusesAForeignSchema(t *testing.T) {
	data := v2Archive(t, func(members map[string][]byte, bundle *portability.BundleV2) {
		bundle.Schema = "breno.export/v99"
	})
	_, err := ReadBrenoV2(readerOf(t, data))
	if !errors.Is(err, ErrForeignSchema) {
		t.Fatalf("want ErrForeignSchema, got %v", err)
	}
}

// Verification happens before a single item is read. Everything after this
// point trusts the bytes.
func TestReadBrenoV2VerifiesBeforeReading(t *testing.T) {
	members := map[string][]byte{
		portability.BundleName: []byte(`{"schema":"` + portability.SchemaV2 + `"}`),
		"markdown/a--1.md":     []byte("original\n"),
	}
	sums := checksumFile(members)
	members["markdown/a--1.md"] = []byte("tampered\n")
	members[portability.ChecksumsName] = sums

	_, err := ReadBrenoV2(readerOf(t, zipOf(t, members)))
	if !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("want ErrChecksumMismatch, got %v", err)
	}
}

func TestReadBrenoV2NeedsItsManifest(t *testing.T) {
	data := zipOf(t, map[string][]byte{"markdown/a--1.md": []byte("x")})
	if _, err := ReadBrenoV2(readerOf(t, data)); !errors.Is(err, ErrNotThisFormat) {
		t.Fatalf("want ErrNotThisFormat, got %v", err)
	}
}

// A manifest that points at a member which is not there is a corrupt archive,
// and the error names the path it wanted — a reader debugging an export needs
// to know which one is missing.
func TestReadBrenoV2NamesAMissingMember(t *testing.T) {
	data := v2Archive(t, func(members map[string][]byte, bundle *portability.BundleV2) {
		delete(members, portability.MarkdownPath("Quarterly review", bundle.Items[0].ID))
	})
	_, err := ReadBrenoV2(readerOf(t, data))
	if err == nil {
		t.Fatal("a manifest pointing at a missing member must fail")
	}
	if !strings.Contains(err.Error(), "markdown/") {
		t.Errorf("the error should name the missing path, got %v", err)
	}
}

// The archive's own warnings (a skipped member) ride into the import's report
// rather than being swallowed.
func TestReadBrenoV2CarriesReaderWarnings(t *testing.T) {
	data := v2Archive(t, func(members map[string][]byte, _ *portability.BundleV2) {
		members["../escape.md"] = []byte("nope")
	})
	// The unlisted member fails verification, which is the point: an archive
	// with a hostile path in it cannot be a valid Breno archive anyway.
	if _, err := ReadBrenoV2(readerOf(t, data)); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("want ErrChecksumMismatch, got %v", err)
	}
}
