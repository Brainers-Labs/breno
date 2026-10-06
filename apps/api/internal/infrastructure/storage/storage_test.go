package storage_test

import (
	"path/filepath"
	"strings"
	"testing"

	"company-brain/api/internal/infrastructure/storage"
)

// Display names accept any Unicode, so the storage path must carry nothing
// of the user's filename but a plain extension.
func TestGenerateDatedPath_NoUserTextInPath(t *testing.T) {
	const id = "123e4567-e89b-12d3-a456-426614174000"
	cases := map[string]string{
		"Report (final).PDF":         ".pdf",
		"résumé.docx":                ".docx",
		"会议记录.md":                    ".md",
		"no-extension":               ".bin",
		"weird.ext with space":       ".bin",
		"evil.p$f":                   ".bin",
		"spoof.ｐｄｆ":                  ".bin", // full-width letters are not ASCII
		"x.averyveryverylongext":     ".bin",
		"..-etc-passwd":              ".bin",
		"Why? It's: done.md":         ".md",
		"name.tar.gz":                ".gz",
		"trailing.":                  ".bin",
		"dots/../../escape.txt":      ".txt",
		`C:\fakepath\..\..\boot.ini`: ".ini",
	}
	for name, wantExt := range cases {
		p := storage.GenerateDatedPath(name, id)
		if !filepath.IsLocal(p) {
			t.Errorf("%q -> %q is not a local path", name, p)
		}
		base := filepath.Base(p)
		if base != id+wantExt {
			t.Errorf("%q -> base %q, want %q", name, base, id+wantExt)
		}
		if strings.Count(p, "/") != 3 {
			t.Errorf("%q -> %q, want yyyy/mm/dd/<id><ext>", name, p)
		}
	}
}
