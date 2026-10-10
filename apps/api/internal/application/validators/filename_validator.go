package validators

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxFilenameBytes caps a display filename. 255 bytes is the common
// filesystem limit, so a name that round-trips through an export stays legal.
const MaxFilenameBytes = 255

// maxKeptExtensionBytes bounds the extension preserved when a long name is
// truncated; anything longer is not a real extension.
const maxKeptExtensionBytes = 16

// FilenameValidator turns a user-supplied filename or note title into a safe
// DISPLAY name.
//
// It deliberately accepts any Unicode text — "Report (final).pdf", "Q3, plan
// .docx", "résumé.pdf", "会议记录.md", a note titled "Why? It's: done". The
// filename is never used to build a filesystem or object-store path: storage
// names are generated server-side from a UUID (storage.GenerateDatedPath),
// and only a whitelisted extension is carried over. So the job here is to
// keep the display name tidy (no control characters, no separators, bounded
// length), not to police punctuation.
type FilenameValidator struct{}

func NewFilenameValidator() *FilenameValidator {
	return &FilenameValidator{}
}

// Validate reports whether filename yields a usable display name.
func (v *FilenameValidator) Validate(filename string) error {
	_, err := SanitizeFilename(filename)
	return err
}

// Sanitize returns the cleaned display name (see SanitizeFilename).
func (v *FilenameValidator) Sanitize(filename string) (string, error) {
	return SanitizeFilename(filename)
}

// SanitizeFilename cleans a user-supplied filename or title:
//   - invalid UTF-8 is dropped;
//   - path separators ('/' and '\') become '-', so a title like "Q3/Q4 plan"
//     keeps its words and can never name a directory;
//   - control characters (NUL, newlines, C1) and invisible bidi/format
//     overrides (which can disguise an extension, e.g. "cod‮fdp.exe")
//     are removed;
//   - surrounding whitespace and trailing dots are trimmed;
//   - the result is capped at MaxFilenameBytes, keeping the extension.
//
// It fails only when nothing usable is left ("", ".", "..").
func SanitizeFilename(name string) (string, error) {
	name = strings.ToValidUTF8(name, "")

	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		switch {
		case r == '/' || r == '\\':
			b.WriteRune('-')
		case r == '\t' || r == '\n' || r == '\r':
			b.WriteRune(' ')
		case unicode.IsControl(r), isInvisibleFormat(r):
			// dropped
		default:
			b.WriteRune(r)
		}
	}

	clean := strings.Join(strings.Fields(b.String()), " ")
	clean = strings.TrimRight(clean, ". ")
	clean = strings.TrimSpace(clean)

	if clean == "" {
		return "", fmt.Errorf("filename cannot be empty")
	}

	return truncateFilename(clean, MaxFilenameBytes), nil
}

// isInvisibleFormat matches the bidirectional overrides/isolates, marks, and
// the BOM: characters that render as nothing but can reorder what the user
// sees. Zero-width joiners stay (emoji sequences use them).
func isInvisibleFormat(r rune) bool {
	switch {
	case r >= 0x202A && r <= 0x202E: // LRE, RLE, PDF, LRO, RLO
		return true
	case r >= 0x2066 && r <= 0x2069: // LRI, RLI, FSI, PDI
		return true
	case r == 0x200E || r == 0x200F || r == 0x061C: // LRM, RLM, ALM
		return true
	case r == 0xFEFF: // BOM / zero-width no-break space
		return true
	}
	return false
}

// truncateFilename shortens name to at most max bytes on a rune boundary,
// preserving a short extension so the file type survives.
func truncateFilename(name string, max int) string {
	if len(name) <= max {
		return name
	}
	ext := filepath.Ext(name)
	if len(ext) > maxKeptExtensionBytes || len(ext) == len(name) {
		ext = ""
	}
	base := name[:len(name)-len(ext)]
	budget := max - len(ext)
	for len(base) > budget {
		_, size := utf8.DecodeLastRuneInString(base)
		base = base[:len(base)-size]
	}
	return strings.TrimSpace(base) + ext
}
