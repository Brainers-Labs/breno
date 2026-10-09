package importer

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// The sensitivity ladder is not an importer invention: migration 070's CHECK
// allows exactly four labels, and the read rule reads an empty one as
// "internal". A label from an archive that is none of those cannot be stored,
// and storing it would read as no label at all — so it becomes the default,
// which is the label the read rule would have applied anyway.
func TestNormaliseSensitivity(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"public", "public"},
		{"Internal", "internal"},
		{"  CONFIDENTIAL  ", "confidential"},
		{"restricted", "restricted"},
		{"", DefaultSensitivity},
		{"secret", DefaultSensitivity},
		{"top-secret", DefaultSensitivity},
	} {
		if got := NormaliseSensitivity(tc.in); got != tc.want {
			t.Errorf("NormaliseSensitivity(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// The rank orders the ladder, so a downgrade can name the highest label the
// caller may set rather than an arbitrary one.
func TestSensitivityRankOrdersTheLadder(t *testing.T) {
	if SensitivityRank("public") >= SensitivityRank("internal") {
		t.Error("public must rank below internal")
	}
	if SensitivityRank("internal") >= SensitivityRank("confidential") {
		t.Error("internal must rank below confidential")
	}
	if SensitivityRank("confidential") >= SensitivityRank("restricted") {
		t.Error("confidential must rank below restricted")
	}
	// An unknown label ranks with the default, because that is what it becomes.
	if SensitivityRank("secret") != SensitivityRank(DefaultSensitivity) {
		t.Error("an unknown label becomes the default, so it must rank as one")
	}
}

// Every list that comes out of an archive goes through this: a vault with
// "#idea #idea" in a note and in its front matter must produce one tag.
func TestDedupeStrings(t *testing.T) {
	got := dedupeStrings([]string{"a", "b", "a", "  b  ", "", "   ", "c"})
	if !sameStrings(got, []string{"a", "b", "c"}) {
		t.Errorf("dedupeStrings = %v", got)
	}
	if got := dedupeStrings(nil); len(got) != 0 {
		t.Errorf("dedupeStrings(nil) = %v", got)
	}
}

// Text is capped, and the cut lands on a rune boundary: a truncated item that
// is not valid UTF-8 would break every consumer downstream of it.
func TestClipTextCutsOnARuneBoundary(t *testing.T) {
	short := "small enough"
	if got, clipped := clipText(short); clipped || got != short {
		t.Errorf("clipText(%q) = (%q, %v)", short, got, clipped)
	}

	// One byte over the limit, with the limit landing inside a two-byte rune.
	s := strings.Repeat("a", MaxItemTextBytes-1) + "é"
	got, clipped := clipText(s)
	if !clipped {
		t.Fatal("text over the limit must be reported as clipped")
	}
	if len(got) != MaxItemTextBytes-1 {
		t.Errorf("clipped length = %d, want %d", len(got), MaxItemTextBytes-1)
	}
	if !utf8.ValidString(got) {
		t.Error("the clipped text must stay valid UTF-8")
	}

	// Exactly at the limit is not over it.
	atLimit := strings.Repeat("a", MaxItemTextBytes)
	if _, clipped := clipText(atLimit); clipped {
		t.Error("text exactly at the limit is not clipped")
	}
}

func TestNormaliseTitle(t *testing.T) {
	if got := normaliseTitle("   "); got != "Untitled" {
		t.Errorf("an empty title = %q", got)
	}
	if got := normaliseTitle("  Spaced  "); got != "Spaced" {
		t.Errorf("title = %q", got)
	}
}

// The archive's own warnings and the report's are one list, so the caller sees
// what could not be taken whole in the order it happened.
func TestArchiveWarnPrefixesTheItem(t *testing.T) {
	a := &Archive{}
	a.warn("A note", "attachment %q was not in the vault", "x.png")
	a.warn("", "this archive carries no files")
	if len(a.Warnings) != 2 {
		t.Fatalf("warnings = %v", a.Warnings)
	}
	if !strings.HasPrefix(a.Warnings[0], "A note: ") {
		t.Errorf("a warning about an item names it: %q", a.Warnings[0])
	}
	if strings.HasPrefix(a.Warnings[1], ": ") {
		t.Errorf("a warning about the archive as a whole has no item prefix: %q", a.Warnings[1])
	}
}
