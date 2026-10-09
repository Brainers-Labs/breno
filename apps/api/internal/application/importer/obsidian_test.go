package importer

import (
	"errors"
	"testing"
)

// A vault is notes, folders and attachments. The mapping the reader promises is
// that a note is an item, a folder is a collection, tags are tags, wikilinks
// are links, and an attachment is its own item so its bytes are re-ingested
// rather than buried inside a note.
func TestReadObsidianVault(t *testing.T) {
	vault := fileSetOf(map[string][]byte{
		"notes/alpha.md": []byte("---\ntitle: Alpha\ntags: [planning, q1]\n---\n\n" +
			"Body of alpha. #idea\n\nSee [[Beta]] for more.\n"),
		"notes/beta.md":     []byte("# Beta\n\nSome text. ![[diagram.png]]\n"),
		"notes/diagram.png": []byte("PNG-BYTES"),
		"top.md":            []byte("A note at the vault root.\n"),
	})

	a, err := ReadObsidian(vault)
	if err != nil {
		t.Fatalf("ReadObsidian: %v", err)
	}
	if a.Format != FormatObsidian {
		t.Errorf("format = %q", a.Format)
	}
	if len(a.Items) != 4 {
		t.Fatalf("want 3 notes and 1 attachment, got %d items: %+v", len(a.Items), a.Items)
	}

	byKey := map[string]Item{}
	for _, it := range a.Items {
		byKey[it.SourceKey] = it
	}

	alpha, ok := byKey["obsidian:notes/alpha.md"]
	if !ok {
		t.Fatalf("alpha is missing; keys are %v", sortedKeys(byKey))
	}
	if alpha.Title != "Alpha" {
		t.Errorf("alpha title = %q; front matter's title wins over the filename", alpha.Title)
	}
	if got := alpha.Text; got == "" || containsAny(got, "---") {
		t.Errorf("alpha text = %q; the body is the text, without the front matter", got)
	}
	if want := []string{"planning", "q1", "idea"}; !sameStrings(alpha.Tags, want) {
		t.Errorf("alpha tags = %v, want %v", alpha.Tags, want)
	}
	if want := []string{"notes"}; !sameStrings(alpha.Collections, want) {
		t.Errorf("alpha collections = %v, want %v — a folder is where a note lives", alpha.Collections, want)
	}
	if want := []string{"obsidian:notes/beta.md"}; !sameStrings(alpha.Links, want) {
		t.Errorf("alpha links = %v, want %v", alpha.Links, want)
	}

	beta := byKey["obsidian:notes/beta.md"]
	// With no front matter the filename is the title — in Obsidian the filename
	// *is* the note's name, and the heading inside it is a line of the note that
	// may be absent, repeated, or different. Taking the heading would make a
	// title depend on how the body happens to be written.
	if beta.Title != "beta" {
		t.Errorf("beta title = %q, want the filename's own spelling", beta.Title)
	}
	// A heading is not a tag: "# Beta" is a heading, "#idea" is a tag.
	if len(beta.Tags) != 0 {
		t.Errorf("beta tags = %v, want none — a Markdown heading is not a tag", beta.Tags)
	}
	if want := []string{"obsidian:notes/diagram.png"}; !sameStrings(beta.Links, want) {
		t.Errorf("beta links = %v, want %v", beta.Links, want)
	}

	diagram := byKey["obsidian:notes/diagram.png"]
	if diagram.File == nil || string(diagram.File.Bytes) != "PNG-BYTES" {
		t.Errorf("the attachment's bytes must survive as their own item, got %+v", diagram.File)
	}
	if diagram.SourceType != "file" {
		t.Errorf("attachment source type = %q", diagram.SourceType)
	}

	// The vault root is not a collection: a note at the top level belongs to
	// none, and inventing one would file it under the upload's name.
	if top := byKey["obsidian:top.md"]; len(top.Collections) != 0 {
		t.Errorf("a root note has collections %v, want none", top.Collections)
	}
}

// Obsidian's own bookkeeping is not knowledge. Reading .obsidian/ would import
// the app's settings as notes about the workspace.
func TestReadObsidianIgnoresBookkeeping(t *testing.T) {
	vault := fileSetOf(map[string][]byte{
		"real.md":                   []byte("Real note.\n"),
		".obsidian/workspace.json":  []byte(`{"x":1}`),
		".obsidian/plugins/app.md":  []byte("Plugin readme.\n"),
		".trash/deleted.md":         []byte("Deleted note.\n"),
		".hidden.md":                []byte("A dotfile.\n"),
		".git/COMMIT_EDITMSG.md":    []byte("Commit.\n"),
		"notes/.smart-env/cache.md": []byte("Cache.\n"),
	})
	a, err := ReadObsidian(vault)
	if err != nil {
		t.Fatalf("ReadObsidian: %v", err)
	}
	if len(a.Items) != 1 || a.Items[0].SourceKey != "obsidian:real.md" {
		t.Fatalf("want only real.md, got %+v", a.Items)
	}
}

// A vault's notes are the knowledge; an archive with no notes is not this
// format, and saying so is what lets auto-detection try the next candidate.
func TestReadObsidianRequiresANote(t *testing.T) {
	_, err := ReadObsidian(fileSetOf(map[string][]byte{"photo.png": []byte("x")}))
	if !errors.Is(err, ErrNotThisFormat) {
		t.Fatalf("want ErrNotThisFormat, got %v", err)
	}
}

// An empty file is not a note: importing it would create an item with no text
// that no search can ever return.
func TestReadObsidianSkipsEmptyFiles(t *testing.T) {
	a, err := ReadObsidian(fileSetOf(map[string][]byte{
		"empty.md":   []byte(""),
		"blank.md":   []byte("   \n\n"),
		"meta.md":    []byte("---\ntags: [x]\n---\n"),
		"content.md": []byte("Text.\n"),
	}))
	if err != nil {
		t.Fatalf("ReadObsidian: %v", err)
	}
	keys := []string{}
	for _, it := range a.Items {
		keys = append(keys, it.SourceKey)
	}
	// meta.md has front matter and no body. It is kept: the front matter is the
	// only thing that said anything, and dropping it would drop a tagged item.
	if !sameStrings(keys, []string{"obsidian:content.md", "obsidian:meta.md"}) {
		t.Errorf("items = %v", keys)
	}
}

// A link to a note that was not exported is a dangling link in the vault
// itself, not an import failure, and a note linking to itself is not a link.
func TestReadObsidianToleratesDanglingAndSelfLinks(t *testing.T) {
	a, err := ReadObsidian(fileSetOf(map[string][]byte{
		"a.md": []byte("Links [[Nowhere]] and [[a]].\n"),
	}))
	if err != nil {
		t.Fatalf("ReadObsidian: %v", err)
	}
	if len(a.Items) != 1 {
		t.Fatalf("want one item, got %d", len(a.Items))
	}
	if len(a.Items[0].Links) != 0 {
		t.Errorf("links = %v, want none", a.Items[0].Links)
	}
}

// An alias is how a vault names a note that lives under another name; a link
// using it must resolve to the note that declared it.
func TestReadObsidianResolvesAliasesAndPaths(t *testing.T) {
	a, err := ReadObsidian(fileSetOf(map[string][]byte{
		"notes/target.md": []byte("---\naliases: [Alias One, \"Two\"]\n---\n\nThe target.\n"),
		"linker.md":       []byte("See [[Alias One]], [[notes/target]], and [[target.md]].\n"),
	}))
	if err != nil {
		t.Fatalf("ReadObsidian: %v", err)
	}
	var linker Item
	for _, it := range a.Items {
		if it.SourceKey == "obsidian:linker.md" {
			linker = it
		}
	}
	if want := []string{"obsidian:notes/target.md"}; !sameStrings(linker.Links, want) {
		t.Errorf("links = %v, want %v — an alias, a path and a filename all name the same note", linker.Links, want)
	}
}

// A tag or a link inside a fenced code block is an example, not a fact about
// the note.
func TestReadObsidianIgnoresCodeBlocks(t *testing.T) {
	a, err := ReadObsidian(fileSetOf(map[string][]byte{
		"a.md":     []byte("Real. #realtag\n\n```\n#example [[Other]]\n```\n"),
		"other.md": []byte("Other.\n"),
	}))
	if err != nil {
		t.Fatalf("ReadObsidian: %v", err)
	}
	var note Item
	for _, it := range a.Items {
		if it.SourceKey == "obsidian:a.md" {
			note = it
		}
	}
	if !sameStrings(note.Tags, []string{"realtag"}) {
		t.Errorf("tags = %v, want [realtag]", note.Tags)
	}
	if len(note.Links) != 0 {
		t.Errorf("links = %v, want none — a link in a code block is an example", note.Links)
	}
}

func TestReadObsidianReadsFrontMatterDatesAndLabels(t *testing.T) {
	a, err := ReadObsidian(fileSetOf(map[string][]byte{
		"a.md": []byte("---\ncreated: 2024-01-02\nupdated: 2024-03-04T05:06:07Z\n" +
			"sensitivity: confidential\nvisibility: private\nspace: Engineering\n---\n\nBody.\n"),
	}))
	if err != nil {
		t.Fatalf("ReadObsidian: %v", err)
	}
	it := a.Items[0]
	if it.CreatedAt.IsZero() || it.UpdatedAt.IsZero() {
		t.Errorf("dates were not read: created=%v updated=%v", it.CreatedAt, it.UpdatedAt)
	}
	if it.Sensitivity != "confidential" || it.Visibility != "private" || it.SpaceName != "Engineering" {
		t.Errorf("labels were not read: %+v", it)
	}
}

// containsAny is a small local helper so the assertions read as what they mean.
func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if len(sub) > 0 && len(s) >= len(sub) && indexOf(s, sub) >= 0 {
			return true
		}
	}
	return false
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func sameStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
