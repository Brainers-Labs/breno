package importer

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// Notion appends a 32-hex id to every page, folder and database it exports.
// That suffix is bookkeeping, not part of the name, and it is also what
// identifies an archive as a Notion export.
const (
	idRoadmap = "1f2a3b4c5d6e7f8091a2b3c4d5e6f708"
	idProject = "2f2a3b4c5d6e7f8091a2b3c4d5e6f708"
	idKickoff = "3f2a3b4c5d6e7f8091a2b3c4d5e6f708"
	idCRM     = "4f2a3b4c5d6e7f8091a2b3c4d5e6f708"
	idBig     = "5f2a3b4c5d6e7f8091a2b3c4d5e6f708"
)

func TestReadNotionExport(t *testing.T) {
	fs := fileSetOf(map[string][]byte{
		"Export-abc123/Roadmap " + idRoadmap + ".md":                            []byte("The roadmap. ![](diagram.png)\n"),
		"Export-abc123/Projects " + idProject + "/Kickoff " + idKickoff + ".md": []byte("Kickoff notes.\n"),
		"Export-abc123/diagram.png":                                             []byte("PNG-BYTES"),
		"Export-abc123/CRM " + idCRM + ".csv":                                   []byte("Name,Stage\nAcme,Won\nBeta,Lost\n"),
		"Export-abc123/CRM " + idCRM + "_all.csv":                               []byte("Name,Stage,Owner\nAcme,Won,Ada\nBeta,Lost,Grace\nGamma,Open,Ada\n"),
	})

	a, err := ReadNotion(fs)
	if err != nil {
		t.Fatalf("ReadNotion: %v", err)
	}
	if a.Format != FormatNotion {
		t.Errorf("format = %q", a.Format)
	}

	byKey := map[string]Item{}
	for _, it := range a.Items {
		byKey[it.SourceKey] = it
	}

	// The id suffix comes off the title and the folder becomes a collection —
	// Notion's folders are its page tree, which is what a collection is.
	roadmap, ok := byKey["notion:Export-abc123/Roadmap "+idRoadmap+".md"]
	if !ok {
		t.Fatalf("the roadmap page is missing; keys are %v", sortedKeys(byKey))
	}
	if roadmap.Title != "Roadmap" {
		t.Errorf("title = %q; the id suffix is not part of the name", roadmap.Title)
	}
	// The export root is Notion's wrapper, not a folder the user made.
	if len(roadmap.Collections) != 0 {
		t.Errorf("root page collections = %v, want none", roadmap.Collections)
	}

	kickoff := byKey["notion:Export-abc123/Projects "+idProject+"/Kickoff "+idKickoff+".md"]
	if kickoff.Title != "Kickoff" {
		t.Errorf("kickoff title = %q", kickoff.Title)
	}
	if want := []string{"Projects"}; !sameStrings(kickoff.Collections, want) {
		t.Errorf("kickoff collections = %v, want %v", kickoff.Collections, want)
	}

	diagram := byKey["notion:Export-abc123/diagram.png"]
	if diagram.File == nil || string(diagram.File.Bytes) != "PNG-BYTES" {
		t.Errorf("the attachment must become its own item, got %+v", diagram.File)
	}
	if want := []string{diagram.SourceKey}; !sameStrings(roadmap.Links, want) {
		t.Errorf("the page should link its attachment, links = %v", roadmap.Links)
	}
}

// Notion writes a database twice: the view as "<Name> <id>.csv" and the whole
// table as "<Name> <id>_all.csv". Reading both would import every row of the
// view a second time.
func TestReadNotionPrefersTheCompleteDatabaseExport(t *testing.T) {
	fs := fileSetOf(map[string][]byte{
		"Export-abc/CRM " + idCRM + ".csv":     []byte("Name\nFrom the view\n"),
		"Export-abc/CRM " + idCRM + "_all.csv": []byte("Name,Owner\nAcme,Ada\n"),
	})
	a, err := ReadNotion(fs)
	if err != nil {
		t.Fatalf("ReadNotion: %v", err)
	}
	var table *Item
	for i := range a.Items {
		if strings.Contains(a.Items[i].Title, "(table)") {
			table = &a.Items[i]
		}
	}
	if table == nil {
		t.Fatalf("no table item; got %+v", a.Items)
	}
	if strings.Contains(table.Text, "From the view") {
		t.Error("the view CSV was read; the _all export is the one to take")
	}
	if !strings.Contains(table.Text, "Acme") {
		t.Errorf("the table should hold the complete export, got %q", table.Text)
	}
	// One table, not two.
	tables := 0
	for _, it := range a.Items {
		if strings.Contains(it.Title, "(table)") {
			tables++
		}
	}
	if tables != 1 {
		t.Errorf("want one table item, got %d", tables)
	}
}

// A small database is expanded: each row becomes an item of its own, so the
// rows are searchable individually rather than only as a wall of CSV.
func TestReadNotionExpandsASmallDatabase(t *testing.T) {
	fs := fileSetOf(map[string][]byte{
		"Export-abc/CRM " + idCRM + "_all.csv": []byte("Name,Stage,Owner\nAcme,Won,Ada\nBeta,Lost,Grace\n"),
	})
	a, err := ReadNotion(fs)
	if err != nil {
		t.Fatalf("ReadNotion: %v", err)
	}
	if len(a.Items) != 3 {
		t.Fatalf("want a table plus two rows, got %d: %+v", len(a.Items), a.Items)
	}
	row := a.Items[1]
	if row.Title != "CRM — Acme" {
		t.Errorf("row title = %q, want the row's first cell as its name", row.Title)
	}
	if !strings.Contains(row.Text, "Stage: Won") || !strings.Contains(row.Text, "Owner: Ada") {
		t.Errorf("row text = %q; a row is its columns labelled", row.Text)
	}
	if row.SourceKey != "notion:Export-abc/CRM "+idCRM+"_all.csv#row/1" {
		t.Errorf("row key = %q", row.SourceKey)
	}
}

// A large table stays a table. Expanding five thousand rows would make five
// thousand items out of one thing the user thinks of as a table.
func TestReadNotionKeepsALargeDatabaseAsATable(t *testing.T) {
	var b strings.Builder
	b.WriteString("Name,Owner\n")
	for i := 0; i < MaxNotionRowsPerDatabase+10; i++ {
		fmt.Fprintf(&b, "Row %d,Someone\n", i)
	}
	fs := fileSetOf(map[string][]byte{
		"Export-abc/Big " + idBig + "_all.csv": []byte(b.String()),
	})
	a, err := ReadNotion(fs)
	if err != nil {
		t.Fatalf("ReadNotion: %v", err)
	}
	if len(a.Items) != 1 {
		t.Fatalf("want one table item, got %d", len(a.Items))
	}
	if a.Items[0].Title != "Big (table)" {
		t.Errorf("title = %q; the database's own name, not the _all spelling", a.Items[0].Title)
	}
}

// An archive Notion wrote but that holds nothing readable is not this format —
// which is what lets auto-detection say so rather than importing an empty
// workspace.
func TestReadNotionRequiresAPageOrDatabase(t *testing.T) {
	_, err := ReadNotion(fileSetOf(map[string][]byte{"Export/photo.png": []byte("x")}))
	if !errors.Is(err, ErrNotThisFormat) {
		t.Fatalf("want ErrNotThisFormat, got %v", err)
	}
}

func TestNotionTitleStripsIDSuffix(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Export-abc/Roadmap " + idRoadmap + ".md", "Roadmap"},
		{"Export-abc/CRM " + idCRM + "_all.csv", "CRM"},
		{"Export-abc/Projects " + idProject + "/Kickoff " + idKickoff + ".md", "Kickoff"},
		{"Export-abc/plain.md", "plain"},
	} {
		if got := notionTitle(tc.in); got != tc.want {
			t.Errorf("notionTitle(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestNotionCollectionDropsTheExportRoot(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Export-abc/note.md", ""},
		{"Export-abc/Projects " + idProject + "/note.md", "Projects"},
		{"Export-abc/Projects " + idProject + "/Q1 " + idKickoff + "/note.md", "Projects/Q1"},
		{"note.md", ""},
	} {
		if got := notionCollection(tc.in); got != tc.want {
			t.Errorf("notionCollection(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// Notion URL-encodes an attachment reference, so "%20" in a link names a file
// with a space in it.
func TestLookupBasenameDecodesURLs(t *testing.T) {
	idx := map[string]string{"my file.pdf": "Export/my file.pdf"}
	if got, ok := lookupBasename(idx, "my%20file.pdf"); !ok || got != "Export/my file.pdf" {
		t.Errorf("lookupBasename = (%q, %v)", got, ok)
	}
	if _, ok := lookupBasename(idx, "missing.pdf"); ok {
		t.Error("a reference to a file that is not there must not resolve")
	}
}
