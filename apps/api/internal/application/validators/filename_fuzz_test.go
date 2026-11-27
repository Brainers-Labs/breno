package validators

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

func FuzzSanitizeFilename(f *testing.F) {
	for _, seed := range []string{
		"report.pdf",
		"Q3/Q4 plan.docx",
		"..\\..\\etc\\passwd",
		"r\u00e9sum\u00e9.md",
		"line\nbreak.txt",
		"cod\u202efdp.exe",
		strings.Repeat("a", 400) + ".pdf",
		".",
		"",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, in string) {
		out, err := SanitizeFilename(in)
		if err != nil {
			if out != "" {
				t.Fatalf("error with non-empty output %q", out)
			}
			return
		}
		if out == "" {
			t.Fatal("nil error with empty output")
		}
		if len(out) > MaxFilenameBytes {
			t.Fatalf("output is %d bytes, max %d", len(out), MaxFilenameBytes)
		}
		if !utf8.ValidString(out) {
			t.Fatalf("output is not valid UTF-8: %q", out)
		}
		if strings.ContainsAny(out, "/\\") {
			t.Fatalf("output still contains a path separator: %q", out)
		}
		for _, r := range out {
			if unicode.IsControl(r) || isInvisibleFormat(r) {
				t.Fatalf("output still contains control/format rune %U: %q", r, out)
			}
		}
	})
}
