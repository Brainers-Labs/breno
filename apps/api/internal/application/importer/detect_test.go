package importer

import (
	"encoding/json"
	"errors"
	"testing"

	"company-brain/api/internal/application/portability"
)

// Auto-detection is the default path, so the order it tries has to be the order
// that cannot be wrong: a manifest nothing else has, then Notion's ids, then
// Notion's CSVs, then a vault.
func TestDetectZip(t *testing.T) {
	for name, tc := range map[string]struct {
		members map[string][]byte
		want    string
	}{
		"a breno archive is its manifest": {
			members: map[string][]byte{
				portability.BundleName: []byte(`{"schema":"breno.export/v2"}`),
				"markdown/a--1.md":     []byte("x"),
			},
			want: FormatBreno,
		},
		"notion ids": {
			members: map[string][]byte{
				"Export-abc/Roadmap " + idRoadmap + ".md": []byte("x"),
			},
			want: FormatNotion,
		},
		"a csv with no ids": {
			members: map[string][]byte{"Export/table.csv": []byte("a,b\n")},
			want:    FormatNotion,
		},
		"markdown alone is a vault": {
			members: map[string][]byte{"notes/a.md": []byte("x")},
			want:    FormatObsidian,
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := readerOf(t, zipOf(t, tc.members))
			if got := detectZip(r); got != tc.want {
				t.Errorf("detectZip = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestReadZipRespectsAnExplicitFormat(t *testing.T) {
	// The bytes look like a vault, but the caller said notion. The caller is
	// taken at their word rather than second-guessed — and ReadNotion reports
	// what it found instead.
	data := zipOf(t, map[string][]byte{"notes/a.md": []byte("x")})
	a, err := ReadZip(FormatObsidian, readerOf(t, data))
	if err != nil {
		t.Fatalf("ReadZip: %v", err)
	}
	if a.Format != FormatObsidian {
		t.Errorf("format = %q", a.Format)
	}
	// Naming a format the archive is not does not fail the import. All three
	// readers read Markdown, so the worst a wrong name costs is metadata read
	// less precisely — here, page titles taken from filenames. Failing instead
	// would punish a caller for a guess the importer can see through.
	notion, err := ReadZip(FormatNotion, readerOf(t, data))
	if err != nil {
		t.Fatalf("a wrong format name must degrade, not fail: %v", err)
	}
	if len(notion.Items) != 1 || notion.Items[0].Title != "a" {
		t.Errorf("want the note read as a page named from its file, got %+v", notion.Items)
	}

	// What does fail is a format that finds nothing at all: an archive with no
	// Markdown and no CSV is not a Notion export, and importing it silently
	// would look like success while bringing nothing in.
	empty := zipOf(t, map[string][]byte{"Export/photo.png": []byte("x")})
	if _, err := ReadZip(FormatNotion, readerOf(t, empty)); err == nil {
		t.Error("an archive with no pages or databases must be reported, not imported as nothing")
	}
}

func TestReadZipRejectsAnUnknownFormat(t *testing.T) {
	data := zipOf(t, map[string][]byte{"a.md": []byte("x")})
	if _, err := ReadZip("evernote", readerOf(t, data)); err == nil {
		t.Fatal("an unknown format name should be an error")
	}
}

func TestValidFormat(t *testing.T) {
	for _, f := range []string{FormatAuto, FormatBreno, FormatObsidian, FormatNotion} {
		if !ValidFormat(f) {
			t.Errorf("%q should be valid", f)
		}
	}
	for _, f := range []string{"", "evernote", "zip", "BRENO"} {
		if ValidFormat(f) {
			t.Errorf("%q should not be valid", f)
		}
	}
}

// A v1 bundle has no ids at all, so identity has to come from the content. The
// key must be stable — the same file imported twice is a no-op — and must
// change when the content does, so an edited re-import is an update.
func TestReadBrenoV1IsContentAddressed(t *testing.T) {
	bundle := func(title, content string) []byte {
		b, _ := json.Marshal(map[string]any{
			"bundle_version": "1.0",
			"documents": []map[string]any{
				{"title": title, "content": content},
			},
		})
		return b
	}

	first, err := ReadBrenoV1(bundle("Note", "the text"))
	if err != nil {
		t.Fatalf("ReadBrenoV1: %v", err)
	}
	again, err := ReadBrenoV1(bundle("Note", "the text"))
	if err != nil {
		t.Fatalf("ReadBrenoV1: %v", err)
	}
	changed, err := ReadBrenoV1(bundle("Note", "the text, edited"))
	if err != nil {
		t.Fatalf("ReadBrenoV1: %v", err)
	}

	if first.Items[0].SourceItemID == "" {
		t.Fatal("a v1 item needs a key, or every import would duplicate it")
	}
	if first.Items[0].SourceItemID != again.Items[0].SourceItemID {
		t.Error("the same content must produce the same key")
	}
	if first.Items[0].SourceItemID == changed.Items[0].SourceItemID {
		t.Error("changed content must produce a different key, or the edit would be lost")
	}
}

// v1 carries no ids, files, tags or provenance — and nothing is invented for
// what it does not carry.
func TestReadBrenoV1InventsNothing(t *testing.T) {
	data := []byte(`{"bundle_version":"1.0","documents":[{"title":"A","content":"text"}]}`)
	a, err := ReadBrenoV1(data)
	if err != nil {
		t.Fatalf("ReadBrenoV1: %v", err)
	}
	it := a.Items[0]
	if len(it.Tags) != 0 || len(it.Versions) != 0 || it.File != nil || it.Provenance != nil {
		t.Errorf("v1 carried none of these; nothing may be invented: %+v", it)
	}
}

func TestReadBrenoV1RejectsOtherJSON(t *testing.T) {
	if _, err := ReadBrenoV1([]byte(`{"hello":"world"}`)); !errors.Is(err, ErrNotThisFormat) {
		t.Errorf("want ErrNotThisFormat, got %v", err)
	}
	if _, err := ReadBrenoV1([]byte("not json")); !errors.Is(err, ErrNotThisFormat) {
		t.Errorf("want ErrNotThisFormat, got %v", err)
	}
}

// A v2 manifest handed over without its archive is still read: the metadata is
// what a manifest is, and the members it points at are simply absent. The
// caller is told, rather than finding out from empty items.
func TestReadBareV2WarnsAboutMissingMembers(t *testing.T) {
	manifest, _ := json.Marshal(map[string]any{
		"schema":    portability.SchemaV2,
		"workspace": map[string]any{"id": "ws-1", "name": "One"},
		"items": []map[string]any{
			{"id": "item-1", "title": "A", "text_path": "markdown/a--item-1.md"},
		},
	})
	a, err := ReadBrenoV1(manifest)
	if err != nil {
		t.Fatalf("a bare v2 manifest should be readable: %v", err)
	}
	if len(a.Items) != 1 || a.Items[0].Title != "A" {
		t.Fatalf("items = %+v", a.Items)
	}
	if a.Items[0].Text != "" {
		t.Errorf("the text is not in the manifest, so it cannot be invented: %q", a.Items[0].Text)
	}
	if len(a.Warnings) == 0 {
		t.Error("the caller must be told that the archive's members are missing")
	}
	if a.Items[0].SourceItemID != "item-1" || a.Items[0].SourceWorkspaceID != "ws-1" {
		t.Errorf("identity should survive: %+v", a.Items[0])
	}
}

func TestDetectBrenoJSON(t *testing.T) {
	for name, tc := range map[string]struct {
		data []byte
		want bool
	}{
		"v2":         {[]byte(`{"schema":"breno.export/v2"}`), true},
		"v1":         {[]byte(`{"bundle_version":"1.0"}`), true},
		"other json": {[]byte(`{"hello":"world"}`), false},
		"not json":   {[]byte("hello"), false},
		"empty":      {nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			if _, ok := DetectBrenoJSON(tc.data); ok != tc.want {
				t.Errorf("DetectBrenoJSON = %v, want %v", ok, tc.want)
			}
		})
	}
}

// A single note uploaded on its own is a one-item vault, not a failure: the
// caller dragged a file in and it should land.
func TestReadFileReadsALooseNote(t *testing.T) {
	a, err := ReadFile(FormatAuto, "note.md", []byte("---\ntags: [x]\n---\n\nHello.\n"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if a.Format != FormatObsidian || len(a.Items) != 1 {
		t.Fatalf("archive = %+v", a)
	}
	if a.Items[0].Text != "Hello." {
		t.Errorf("text = %q", a.Items[0].Text)
	}
}

// A file that is not text cannot become a note by being named like one.
func TestReadFileRefusesNonText(t *testing.T) {
	_, err := ReadFile(FormatObsidian, "photo.png", []byte("\x89PNG"))
	if !errors.Is(err, ErrNotThisFormat) {
		t.Fatalf("want ErrNotThisFormat, got %v", err)
	}
}
