package portability

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
)

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Quarterly review":        "quarterly-review",
		"  Spaces   and   TABs  ": "spaces-and-tabs",
		"Q1/2026 — Planning!":     "q1-2026-planning",
		"!!!":                     "untitled",
		"":                        "untitled",
		"Café notes":              "café-notes",
		"a--b":                    "a-b",
		strings.Repeat("x", 100):  strings.Repeat("x", 60),
	}
	for in, want := range cases {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMarkdownPathIsCollisionFreeAndStable(t *testing.T) {
	// Two items sharing a title must not share a file name — the id suffix is
	// what makes that true.
	a := MarkdownPath("Meeting notes", "11111111-2222-3333-4444-555555555555")
	b := MarkdownPath("Meeting notes", "99999999-8888-7777-6666-555555555555")
	if a == b {
		t.Fatalf("titles collide: %s", a)
	}
	if a != "markdown/meeting-notes--11111111.md" {
		t.Fatalf("unexpected path %q", a)
	}
	// Stable: same input, same path.
	if again := MarkdownPath("Meeting notes", "11111111-2222-3333-4444-555555555555"); again != a {
		t.Fatalf("path not stable: %q vs %q", again, a)
	}
	if v := VersionPath("Meeting notes", "11111111-2222-3333-4444-555555555555", 2); v != "markdown/meeting-notes--11111111.v2.md" {
		t.Fatalf("version path %q", v)
	}
}

func TestSafeFilenameStripsTraversal(t *testing.T) {
	cases := map[string]string{
		"../../../etc/passwd":            "passwd",
		`..\..\windows\system32\cmd.exe`: "cmd.exe",
		"/absolute/path/report.pdf":      "report.pdf",
		"..hidden":                       "hidden",
		"a\x00b\x01c.txt":                "abc.txt",
		"":                               "file",
		"....":                           "file",
	}
	for in, want := range cases {
		if got := SafeFilename(in); got != want {
			t.Errorf("SafeFilename(%q) = %q, want %q", in, got, want)
		}
	}
	// A name that is only separators must still not escape the root.
	for _, dangerous := range []string{"../../x", `..\..\x`, "/etc/shadow"} {
		if got := SafeFilename(dangerous); strings.Contains(got, "..") || strings.Contains(got, "/") {
			t.Errorf("SafeFilename(%q) = %q still dangerous", dangerous, got)
		}
	}
}

// TestFrontMatterQuotesAmbiguousScalars covers the reason every scalar is
// emitted quoted: a title that reads as a YAML boolean or number must come
// back as the string it is.
func TestFrontMatterQuotesAmbiguousScalars(t *testing.T) {
	when := time.Date(2026, 1, 4, 9, 0, 0, 0, time.UTC)
	it := &ItemV2{
		ID:        "11111111-2222-3333-4444-555555555555",
		Title:     "no",
		CreatedAt: when, UpdatedAt: when,
		Tags:        []string{"yes", "123"},
		SourceType:  "upload",
		Visibility:  "workspace",
		Sensitivity: "internal",
	}
	var buf bytes.Buffer
	if err := WriteFrontMatter(&buf, it); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	for _, want := range []string{`title: "no"`, `tags: ["yes", "123"]`, `created: "2026-01-04T09:00:00Z"`} {
		if !strings.Contains(got, want) {
			t.Errorf("front matter missing %q:\n%s", want, got)
		}
	}
	// Every key the format promises is present, even when the value is empty.
	for _, key := range []string{"id", "title", "created", "updated", "tags", "source_type", "source_url", "author", "visibility", "sensitivity", "space", "owner"} {
		if !strings.Contains(got, "\n"+key+": ") {
			t.Errorf("front matter missing key %q:\n%s", key, got)
		}
	}
	if !strings.HasSuffix(got, "---\n\n") {
		t.Errorf("front matter must close with --- and a blank line, got %q", got[len(got)-8:])
	}
}

func TestYamlQuoteEscapes(t *testing.T) {
	cases := map[string]string{
		`He said "hi"`: `"He said \"hi\""`,
		`back\slash`:   `"back\\slash"`,
		"two\nlines":   `"two\nlines"`,
		"tab\there":    `"tab\there"`,
		"bell\x07":     `"bell\u0007"`,
		"plain":        `"plain"`,
	}
	for in, want := range cases {
		if got := yamlQuote(in); got != want {
			t.Errorf("yamlQuote(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestYamlListEmptyIsBrackets(t *testing.T) {
	if got := yamlList(nil); got != "[]" {
		t.Fatalf("nil list = %q, want []", got)
	}
	if got := yamlList([]string{}); got != "[]" {
		t.Fatalf("empty list = %q, want []", got)
	}
}

// TestWriteArchiveProducesVerifiableArchive is the writer's core contract:
// the archive it produces must pass its own checksum file, and a binary
// member must come back byte-exact.
func TestWriteArchiveProducesVerifiableArchive(t *testing.T) {
	when := time.Date(2026, 10, 9, 7, 49, 0, 0, time.UTC)
	itemID := "11111111-2222-3333-4444-555555555555"
	textPath := MarkdownPath("Meeting notes", itemID)
	filePath := FilePath(itemID, "notes.pdf")

	// Bytes that are not valid UTF-8 and include a NUL — if anything treats a
	// member as text, this is what catches it.
	binary := []byte{0x00, 0xff, 0xfe, 0x01, 0x80, 'P', 'D', 'F'}
	body := []byte("Body text\n")

	snap := &Snapshot{
		Bundle: &BundleV2{
			Schema:     SchemaV2,
			ExportedAt: when,
			Scope:      ScopePersonal,
			Workspace:  WorkspaceRef{ID: "w1", Name: "Acme"},
			Items: []ItemV2{{
				ID: itemID, Title: "Meeting notes",
				SourceType: "upload", OriginalFilename: "notes.pdf",
				CreatedAt: when, UpdatedAt: when,
				Visibility: "workspace", Sensitivity: "internal",
				Tags: []string{}, Collections: []string{},
				TextPath: textPath, FilePath: filePath,
			}},
			Files: []FileEntry{},
		},
		Memory:        []byte{},
		Decisions:     []byte{},
		Entities:      []byte{},
		Relationships: []byte{},
		Blobs: []Blob{
			{Path: textPath, ItemID: itemID, Open: func() (io.ReadCloser, error) {
				return io.NopCloser(bytes.NewReader(body)), nil
			}},
			{Path: filePath, ItemID: itemID, IsFile: true, Open: func() (io.ReadCloser, error) {
				return io.NopCloser(bytes.NewReader(binary)), nil
			}},
		},
	}

	var out bytes.Buffer
	if err := WriteArchive(context.Background(), &out, snap); err != nil {
		t.Fatalf("WriteArchive: %v", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatalf("archive unreadable: %v", err)
	}

	// Read every member and hash it exactly as a verifier would.
	members := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		members[f.Name] = b
	}

	// 1. The binary member is byte-exact.
	if got := members[filePath]; !bytes.Equal(got, binary) {
		t.Fatalf("binary member corrupted: %v", got)
	}

	// 2. checksums.sha256 verifies every other member.
	sums := parseChecksums(t, members[ChecksumsName])
	if len(sums) != len(members)-1 {
		t.Fatalf("checksums covers %d members, archive has %d (minus itself)", len(sums), len(members)-1)
	}
	for name, want := range sums {
		data, ok := members[name]
		if !ok {
			t.Errorf("checksums names %s, absent from archive", name)
			continue
		}
		got := sha256.Sum256(data)
		if hex.EncodeToString(got[:]) != want {
			t.Errorf("%s checksum mismatch", name)
		}
	}
	// And the checksum file must not list itself.
	if _, listed := sums[ChecksumsName]; listed {
		t.Error("checksums.sha256 must not contain its own hash")
	}

	// 3. bundle.json carries the same hashes the archive actually has.
	var bundle BundleV2
	if err := json.Unmarshal(members[BundleName], &bundle); err != nil {
		t.Fatalf("bundle.json: %v", err)
	}
	if bundle.Schema != SchemaV2 {
		t.Errorf("schema = %q", bundle.Schema)
	}
	if bundle.Items[0].SHA256Text != sums[textPath] {
		t.Errorf("sha256_text = %q, checksums say %q", bundle.Items[0].SHA256Text, sums[textPath])
	}
	if bundle.Items[0].SHA256File != sums[filePath] {
		t.Errorf("sha256_file = %q, checksums say %q", bundle.Items[0].SHA256File, sums[filePath])
	}
	// files[] covers every member except the manifest itself, which cannot
	// list its own hash; checksums.sha256 covers all of them including the
	// manifest.
	if len(bundle.Files) != len(sums)-1 {
		t.Errorf("files[] has %d entries, checksums has %d (want files = checksums-1)", len(bundle.Files), len(sums))
	}
	if _, listed := sums[BundleName]; !listed {
		t.Error("checksums.sha256 must cover bundle.json")
	}
	for _, f := range bundle.Files {
		if f.Path == BundleName {
			t.Error("bundle.json must not appear in its own files[]")
		}
		if sums[f.Path] != f.SHA256 {
			t.Errorf("files[] entry %s disagrees with checksums", f.Path)
		}
		if f.Bytes != int64(len(members[f.Path])) {
			t.Errorf("files[] entry %s size %d, actual %d", f.Path, f.Bytes, len(members[f.Path]))
		}
	}

	// 4. The always-present directories exist even when empty.
	for _, want := range []string{MemoryFile, DecisionsFile, EntitiesFile, RelationshipsFile, BundleName, ChecksumsName} {
		if _, ok := members[want]; !ok {
			t.Errorf("archive missing %s", want)
		}
	}
	// An export with no memory still carries the member — "none" and "not
	// covered" must not look the same to a reader.
	if len(members[MemoryFile]) != 0 {
		t.Errorf("empty memory member should be empty, got %q", members[MemoryFile])
	}
}

func TestWriteArchiveRejectsUnknownItem(t *testing.T) {
	snap := &Snapshot{
		Bundle: &BundleV2{Schema: SchemaV2, ExportedAt: time.Now()},
		Blobs: []Blob{{Path: "markdown/x--aaaaaaaa.md", ItemID: "ghost", Open: func() (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader("x")), nil
		}}},
	}
	err := WriteArchive(context.Background(), io.Discard, snap)
	if err == nil || !strings.Contains(err.Error(), "unknown item") {
		t.Fatalf("expected unknown-item error, got %v", err)
	}
}

// TestWriteArchiveIsReproducible: same snapshot, same bytes. This is what
// makes the archive's own sha256 meaningful as an integrity check.
func TestWriteArchiveIsReproducible(t *testing.T) {
	when := time.Date(2026, 10, 9, 7, 49, 0, 0, time.UTC)
	build := func() []byte {
		snap := &Snapshot{
			Bundle: &BundleV2{Schema: SchemaV2, ExportedAt: when, Scope: ScopeWorkspace,
				Items: []ItemV2{}, Files: []FileEntry{}},
			Memory: []byte{}, Decisions: []byte{}, Entities: []byte{}, Relationships: []byte{},
		}
		var b bytes.Buffer
		if err := WriteArchive(context.Background(), &b, snap); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	if !bytes.Equal(build(), build()) {
		t.Fatal("two writes of the same snapshot differ")
	}
}

func parseChecksums(t *testing.T, data []byte) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "  ", 2)
		if len(parts) != 2 {
			t.Fatalf("malformed checksum line %q", line)
		}
		if len(parts[0]) != 64 {
			t.Fatalf("malformed sha256 %q", parts[0])
		}
		out[parts[1]] = parts[0]
	}
	return out
}
