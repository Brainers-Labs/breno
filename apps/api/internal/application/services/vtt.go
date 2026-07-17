package services

import (
	"regexp"
	"strings"
)

// subtitleLangs is the yt-dlp --sub-langs selector. English variants first,
// then any language: a transcript in the video's own language beats none.
const subtitleLangs = "en.*,en,-live_chat"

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
