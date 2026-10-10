package validators_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"company-brain/api/internal/application/validators"
)

// Display names accept any Unicode; the ones the old ASCII-only regex
// rejected must now pass through unchanged.
func TestSanitizeFilename_AcceptsCommonNames(t *testing.T) {
	for _, name := range []string{
		"Report (final).pdf",
		"Q3, plan.docx",
		"résumé.pdf",
		"会议记录.md",
		"Why? It's: done.md",
		"Weekly sync: Q3 roadmap & budget.md",
		"Ünïcödé — notes [v2] #1 @team 100%.txt",
		"emoji 👩‍💻 notes.md",
	} {
		got, err := validators.SanitizeFilename(name)
		if err != nil {
			t.Errorf("SanitizeFilename(%q) rejected: %v", name, err)
			continue
		}
		if got != name {
			t.Errorf("SanitizeFilename(%q) = %q, want unchanged", name, got)
		}
	}
}

func TestSanitizeFilename_Cleans(t *testing.T) {
	cases := []struct{ in, want string }{
		{"  padded name.md  ", "padded name.md"},
		{"../etc/passwd", "..-etc-passwd"},
		{`C:\fakepath\file.pdf`, "C:-fakepath-file.pdf"},
		{"Q3/Q4 plan.md", "Q3-Q4 plan.md"},
		{"file\x00.txt", "file.txt"},
		{"line\nbreak\ttab.md", "line break tab.md"},
		{"bell\x07\x1b[31m.md", "bell[31m.md"},
		{"cod\u202Efdp.exe", "codfdp.exe"}, // RLO extension spoof removed
		{"\uFEFFbom.md", "bom.md"},
		{"trailing dots...", "trailing dots"},
		{"bad\xffutf8.md", "badutf8.md"},
	}
	for _, c := range cases {
		got, err := validators.SanitizeFilename(c.in)
		if err != nil {
			t.Errorf("SanitizeFilename(%q) error: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("SanitizeFilename(%q) = %q, want %q", c.in, got, c.want)
		}
		if strings.ContainsAny(got, "/\\\x00") {
			t.Errorf("SanitizeFilename(%q) = %q still contains a separator or NUL", c.in, got)
		}
	}
}

func TestSanitizeFilename_RejectsEmpty(t *testing.T) {
	for _, in := range []string{"", "   ", ".", "..", "....", "\x00\x01", "\u202E"} {
		if got, err := validators.SanitizeFilename(in); err == nil {
			t.Errorf("SanitizeFilename(%q) = %q, want an error", in, got)
		}
	}
}

func TestSanitizeFilename_CapsLengthKeepingExtension(t *testing.T) {
	long := strings.Repeat("é", 300) + ".pdf" // 600 bytes of base
	got, err := validators.SanitizeFilename(long)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > validators.MaxFilenameBytes {
		t.Fatalf("len = %d bytes, want <= %d", len(got), validators.MaxFilenameBytes)
	}
	if !strings.HasSuffix(got, ".pdf") {
		t.Fatalf("extension lost: %q", got[len(got)-8:])
	}
	if !utf8.ValidString(got) {
		t.Fatal("truncation split a rune")
	}
}

func TestFilenameValidator_ValidateMatchesSanitize(t *testing.T) {
	v := validators.NewFilenameValidator()
	if err := v.Validate("Report (final).pdf"); err != nil {
		t.Fatalf("Validate rejected a common name: %v", err)
	}
	if err := v.Validate(".."); err == nil {
		t.Fatal("Validate accepted an empty-after-cleaning name")
	}
}
