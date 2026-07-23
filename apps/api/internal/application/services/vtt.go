package services

import (
	"regexp"
	"strings"
)

// fetchYouTubeCaptions runs two yt-dlp passes, never one broad one — an
// earlier version of this fix tried "--sub-langs all" with --write-auto-subs
// and discovered live that YouTube auto-translates the original ASR track
// into whichever of ~150 languages are requested, on demand; asking for "all"
// languages triggered ~150 translation calls and hit YouTube's rate limit
// (HTTP 429) partway through. The two passes below never trigger that:
//
//   - manualSubtitleLangs requests only a manually-authored English track —
//     these are pre-existing files, not synthesized per-request, so "all"
//     would be safe too, but a video can carry dozens of real community
//     translations (a popular TED talk has 100+) and downloading every one
//     just to pick a single file is wasteful. A manual English track, when
//     present, is a trustworthy human translation regardless of the video's
//     spoken language, so it's fetched directly rather than guessed at.
//   - autoOriginalSubtitleLang requests only the "-orig" auto-caption
//     track — YouTube's own naming for the single real ASR pass over the
//     video's actual audio, as opposed to every on-demand translation of it.
//     This is what fixes the reported bug: a Hausa video's real transcript
//     is "ha-orig", not the "en" translation of a mistranscribed ASR pass.
const manualSubtitleLangs = "en,-live_chat"
const autoOriginalSubtitleLang = ".*-orig,-live_chat"

var (
	vttCueTimingRe = regexp.MustCompile(`^\d{2}:\d{2}:\d{2}[.,]\d{3}\s+-->`)
	vttInlineTagRe = regexp.MustCompile(`</?[cvibu][^>]*>`)
	vttTimestampRe = regexp.MustCompile(`<\d{2}:\d{2}:\d{2}[.,]\d{3}>`)
	vttSpaceRe     = regexp.MustCompile(`\s+`)
)

// parseVTT turns a WebVTT caption track into plain prose.
//
// Auto-generated YouTube tracks are the hard case: they roll captions by
// repeating the previous line with one new word appended, so a naive
// concatenation repeats nearly every word. Consecutive duplicate lines are
// therefore dropped, which collapses the roll-up back to the spoken text.
func parseVTT(raw string) string {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")

	var out []string
	var last string

	for _, line := range lines {
		line = strings.TrimSpace(line)

		switch {
		case line == "",
			line == "WEBVTT",
			strings.HasPrefix(line, "NOTE "),
			strings.HasPrefix(line, "Kind:"),
			strings.HasPrefix(line, "Language:"),
			strings.HasPrefix(line, "STYLE"),
			vttCueTimingRe.MatchString(line):
			continue
		}

		// Cue identifiers are bare numbers on their own line.
		if isCueIndex(line) {
			continue
		}

		line = vttTimestampRe.ReplaceAllString(line, "")
		line = vttInlineTagRe.ReplaceAllString(line, "")
		line = vttSpaceRe.ReplaceAllString(line, " ")
		line = strings.TrimSpace(line)

		if line == "" || line == last {
			continue
		}
		out = append(out, line)
		last = line
	}

	return strings.TrimSpace(strings.Join(out, " "))
}

// isCueIndex reports whether s is a bare cue number on its own line.
func isCueIndex(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
