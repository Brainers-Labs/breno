package importer

import (
	"testing"
	"time"
)

func TestFrontMatterSplitsBody(t *testing.T) {
	src := "---\ntitle: \"Quarterly review\"\n---\n\nThe body.\n"
	fm, body := frontMatter(src)
	if got := fmString(fm, "title"); got != "Quarterly review" {
		t.Errorf("title = %q", got)
	}
	if body != "\nThe body.\n" {
		t.Errorf("body = %q; the body must be byte-for-byte what follows the closing delimiter", body)
	}
}

// Front matter is the format's one footgun: a title that reads as a boolean or
// a number in an unquoted scalar. Quoted scalars are unquoted to exactly the
// string that was written, never to a typed value.
func TestFrontMatterKeepsQuotedScalarsAsStrings(t *testing.T) {
	fm, _ := frontMatter("---\ntitle: \"no\"\ncount: \"123\"\nflag: \"true\"\n---\n\nx\n")
	for key, want := range map[string]string{"title": "no", "count": "123", "flag": "true"} {
		if got := fmString(fm, key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestFrontMatterEscapesInsideQuotes(t *testing.T) {
	fm, _ := frontMatter("---\ntitle: \"a \\\"quoted\\\" name\\\\with a slash\"\n---\n\nx\n")
	if got, want := fmString(fm, "title"), `a "quoted" name\with a slash`; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
}

func TestFrontMatterLists(t *testing.T) {
	fm, _ := frontMatter("---\ntags: [\"planning\", 'q1', unquoted]\naliases:\n  - First\n  - Second\n---\n\nx\n")
	if got, want := len(fmStrings(fm, "tags")), 3; got != want {
		t.Errorf("inline list has %d items, want %d", got, want)
	}
	if got := fmStrings(fm, "tags")[2]; got != "unquoted" {
		t.Errorf("third tag = %q", got)
	}
	aliases := fmStrings(fm, "aliases")
	if len(aliases) != 2 || aliases[0] != "First" || aliases[1] != "Second" {
		t.Errorf("block list = %v", aliases)
	}
}

// A list value written as a bare string is one item, not a rune slice: "tags:
// planning" is how a person writes one tag.
func TestFrontMatterScalarList(t *testing.T) {
	fm, _ := frontMatter("---\ntags: planning, q1\n---\n\nx\n")
	got := fmStrings(fm, "tags")
	if len(got) != 2 || got[0] != "planning" || got[1] != "q1" {
		t.Errorf("tags = %v", got)
	}
}

func TestFrontMatterCommentsAndCRLF(t *testing.T) {
	src := "---\r\ntitle: Hello # not part of the title\r\n# a whole-line comment\r\ntags: [a]\r\n---\r\n\r\nbody\r\n"
	fm, body := frontMatter(src)
	if got := fmString(fm, "title"); got != "Hello" {
		t.Errorf("title = %q; a trailing comment is not part of the value", got)
	}
	if got := fmString(fm, "tags"); got == "" {
		t.Error("tags were lost")
	}
	if body != "\r\nbody\r\n" {
		t.Errorf("body = %q", body)
	}
}

func TestFrontMatterAbsent(t *testing.T) {
	for name, src := range map[string]string{
		"no delimiters": "# A heading\n\nbody\n",
		"blank first":   "\n---\ntitle: x\n---\n\nbody\n",
		"unclosed":      "---\ntitle: x\n\nbody\n",
	} {
		t.Run(name, func(t *testing.T) {
			fm, body := frontMatter(src)
			if fm != nil {
				t.Errorf("want no front matter, got %v", fm)
			}
			if body != src {
				t.Errorf("the body must be the source unchanged, got %q", body)
			}
		})
	}
}

// A leading byte-order mark is what a Windows editor adds. It must not become
// part of the first key — with it, "---" is not the first line and the whole
// block is lost.
func TestFrontMatterStripsBOM(t *testing.T) {
	// Spelled as bytes rather than as an escape: the mark is invisible in a
	// source file, and one that survives into a string literal is one an editor
	// or a patch can silently eat.
	bom := string([]byte{0xEF, 0xBB, 0xBF})
	fm, _ := frontMatter(bom + "---\ntitle: Hello\n---\n\nbody\n")
	if got := fmString(fm, "title"); got != "Hello" {
		t.Errorf("title = %q", got)
	}
}

// A key nothing reads is left out rather than guessed at, and never costs the
// body.
func TestFrontMatterIgnoresNestedKeys(t *testing.T) {
	fm, body := frontMatter("---\ntitle: x\nnested:\n  inner: y\ndeep:\n  - a\n---\n\nbody\n")
	if _, ok := fm["inner"]; ok {
		t.Error("an indented key is not a top-level key")
	}
	if got := fmString(fm, "title"); got != "x" {
		t.Errorf("title = %q", got)
	}
	if body != "\nbody\n" {
		t.Errorf("body = %q", body)
	}
}

func TestParseTimeLayouts(t *testing.T) {
	want := time.Date(2024, 1, 2, 15, 4, 5, 0, time.UTC)
	for _, raw := range []string{
		"2024-01-02T15:04:05Z",
		"2024-01-02T15:04:05",
		"2024-01-02 15:04:05",
		"2024/01/02 15:04:05",
	} {
		if got := parseTime(raw); !got.Equal(want) {
			t.Errorf("parseTime(%q) = %v, want %v", raw, got, want)
		}
	}
	// A date without a time is midnight UTC, not a local midnight: an import
	// must not depend on where it ran.
	if got := parseTime("2024-01-02"); !got.Equal(time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("date-only = %v", got)
	}
	if got := parseTime("2024-01-02 15:04"); !got.Equal(time.Date(2024, 1, 2, 15, 4, 0, 0, time.UTC)) {
		t.Errorf("minute precision = %v", got)
	}
	// Obsidian writes milliseconds.
	if got := parseTime("2024-01-02T15:04:05.000Z"); !got.Equal(want) {
		t.Errorf("milliseconds = %v", got)
	}
	// A bare Unix timestamp, in seconds and in milliseconds.
	if got := parseTime("1704207845"); !got.Equal(time.Unix(1704207845, 0).UTC()) {
		t.Errorf("unix seconds = %v", got)
	}
	if got := parseTime("1704207845000"); !got.Equal(time.UnixMilli(1704207845000).UTC()) {
		t.Errorf("unix millis = %v", got)
	}
	// An unparsable value is no value.
	for _, raw := range []string{"", "yesterday", "not a date"} {
		if got := parseTime(raw); !got.IsZero() {
			t.Errorf("parseTime(%q) = %v, want the zero time", raw, got)
		}
	}
}
