package services

import (
	"os"
	"strings"
	"testing"
)

// A real auto-generated YouTube track, captured with the same yt-dlp flags the
// service uses. Synthetic fixtures miss what actually breaks parsers here:
// cue settings appended to the timing line (align:start position:0%),
// whitespace-only cues, per-word inline timestamps, and the roll-up repetition
// that makes a naive join stutter every word.
func TestParseVTTOnRealYouTubeCaptions(t *testing.T) {
	raw, err := os.ReadFile("testdata/youtube_autocaptions.vtt")
	if err != nil {
		t.Fatalf("fixture unreadable: %v", err)
	}

	got := parseVTT(string(raw))

	if strings.Contains(got, "<") || strings.Contains(got, "-->") || strings.Contains(got, "align:start") {
		t.Errorf("markup survived parsing: %.200s", got)
	}
	if !strings.HasPrefix(got, "Hi, I'm Sungs, one of the co-founders of Recall.") {
		t.Errorf("transcript did not reconstruct cleanly, got: %.120s", got)
	}

	// Roll-up captions repeat each line with a word appended; failing to
	// collapse them inflates the text several-fold rather than shrinking it.
	if len(got) >= len(raw)/2 {
		t.Errorf("parsed text is %d chars from %d of VTT — roll-up duplication was not collapsed", len(got), len(raw))
	}

	// The stutter signature: a naive join repeats the opening phrase.
	if strings.Count(got, "one of the co-founders") != 1 {
		t.Errorf("phrase repeated %d times — dedup failed", strings.Count(got, "one of the co-founders"))
	}
}

func TestParseVTTStripsCuesAndTimings(t *testing.T) {
	raw := `WEBVTT
Kind: captions
Language: en

1
00:00:01.000 --> 00:00:04.000
Welcome to the show.

2
00:00:04.000 --> 00:00:07.500
Today we discuss Go concurrency.
`
	got := parseVTT(raw)
	want := "Welcome to the show. Today we discuss Go concurrency."
	if got != want {
		t.Errorf("parseVTT() = %q, want %q", got, want)
	}
}

// YouTube's auto-captions roll up: each cue repeats the previous line with a
// word appended. Naive joining repeats almost every word, so duplicates must
// collapse.
func TestParseVTTCollapsesRollUpDuplicates(t *testing.T) {
	raw := `WEBVTT

00:00:01.000 --> 00:00:02.000
the quick brown

00:00:02.000 --> 00:00:03.000
the quick brown

00:00:03.000 --> 00:00:04.000
fox jumps over
`
	got := parseVTT(raw)
	want := "the quick brown fox jumps over"
	if got != want {
		t.Errorf("parseVTT() = %q, want %q", got, want)
	}
}

func TestParseVTTStripsInlineTagsAndTimestamps(t *testing.T) {
	raw := `WEBVTT

00:00:01.000 --> 00:00:04.000
<c.colorE5E5E5>Hello</c> <00:00:02.500><c> world</c>
`
	got := parseVTT(raw)
	if strings.Contains(got, "<") || strings.Contains(got, "00:00:02.500") {
		t.Errorf("parseVTT() left markup or timestamps in %q", got)
	}
	if !strings.Contains(got, "Hello") || !strings.Contains(got, "world") {
		t.Errorf("parseVTT() dropped spoken text: %q", got)
	}
}

func TestParseVTTEmptyTrack(t *testing.T) {
	if got := parseVTT("WEBVTT\n\n"); got != "" {
		t.Errorf("parseVTT() on an empty track = %q, want empty", got)
	}
}

func TestIsCueIndex(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want bool
	}{
		{"1", true},
		{"427", true},
		{"", false},
		{"00:00:01.000", false},
		{"Hello", false},
		{"1a", false},
	} {
		if got := isCueIndex(tc.in); got != tc.want {
			t.Errorf("isCueIndex(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
