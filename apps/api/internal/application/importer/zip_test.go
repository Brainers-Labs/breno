package importer

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// An untrusted archive is hostile by assumption. Every path that would resolve
// outside the archive root is refused, and refusing it must not be the same as
// failing the import: the other members are still knowledge.
func TestReaderRefusesHostilePaths(t *testing.T) {
	data := zipOf(t, map[string][]byte{
		"notes/good.md":       []byte("# good\n"),
		"../escape.md":        []byte("# escape\n"),
		"/absolute.md":        []byte("# absolute\n"),
		"C:/drive.md":         []byte("# drive\n"),
		"nested/../../up.md":  []byte("# up\n"),
		"notes/../sibling.md": []byte("# sibling\n"),
	})
	r := readerOf(t, data)

	names := r.Names()
	for _, bad := range []string{"../escape.md", "/absolute.md", "C:/drive.md", "nested/../../up.md"} {
		if r.Has(bad) {
			t.Errorf("%q should not be readable", bad)
		}
	}
	// "notes/../sibling.md" resolves inside the archive, so it is safe and kept
	// under its cleaned path. Refusing it would drop a file for no reason.
	if !r.Has("sibling.md") {
		t.Errorf("a path that cleans to a safe location should be kept; got %v", names)
	}
	if !r.Has("notes/good.md") {
		t.Errorf("a safe member was dropped; got %v", names)
	}
	if len(r.Warnings()) != 4 {
		t.Errorf("want 4 warnings for 4 hostile paths, got %d: %v", len(r.Warnings()), r.Warnings())
	}
}

// The size cap is checked before the archive is parsed, so an upload that is
// already too big never becomes a zip.Reader.
func TestReaderRejectsOversizedArchive(t *testing.T) {
	_, err := NewReader(bytes.NewReader(nil), MaxArchiveBytes+1)
	if err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("want an oversize error, got %v", err)
	}
}

func TestVerifyChecksumsAcceptsAGoodArchive(t *testing.T) {
	data := zipWithChecksums(t, map[string][]byte{
		"markdown/a--12345678.md": []byte("---\nid: 1\n---\n\nhello\n"),
		"bundle.json":             []byte(`{"schema":"breno.export/v2"}`),
	})
	if err := readerOf(t, data).VerifyChecksums(); err != nil {
		t.Fatalf("a well-formed archive should verify: %v", err)
	}
}

// The bytes must be the bytes: a member edited after the checksum file was
// written is caught even though every listed path is present.
func TestVerifyChecksumsCatchesEditedContent(t *testing.T) {
	members := map[string][]byte{
		"markdown/a--12345678.md": []byte("original\n"),
		"bundle.json":             []byte(`{"schema":"breno.export/v2"}`),
	}
	sums := checksumFile(members)
	members["markdown/a--12345678.md"] = []byte("tampered\n")
	members["checksums.sha256"] = sums

	err := readerOf(t, zipOf(t, members)).VerifyChecksums()
	if !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("want a checksum mismatch, got %v", err)
	}
	if !strings.Contains(err.Error(), "markdown/a--12345678.md") {
		t.Errorf("the error should name the offending path, got %v", err)
	}
}

// The other direction: a member added after the archive was sealed is refused
// even though everything listed still hashes correctly. Otherwise a valid
// manifest would be a carrier for anything.
func TestVerifyChecksumsCatchesAnUnlistedMember(t *testing.T) {
	members := map[string][]byte{
		"markdown/a--12345678.md": []byte("original\n"),
		"bundle.json":             []byte(`{"schema":"breno.export/v2"}`),
	}
	members["checksums.sha256"] = checksumFile(members)
	members["markdown/extra.md"] = []byte("smuggled\n")

	err := readerOf(t, zipOf(t, members)).VerifyChecksums()
	if !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("want a checksum mismatch, got %v", err)
	}
	if !strings.Contains(err.Error(), "not listed") {
		t.Errorf("the error should say the member was not listed, got %v", err)
	}
}

func TestVerifyChecksumsRequiresTheFile(t *testing.T) {
	data := zipOf(t, map[string][]byte{"bundle.json": []byte(`{}`)})
	err := readerOf(t, data).VerifyChecksums()
	if !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("an archive with no checksums.sha256 must be refused, got %v", err)
	}
}

// A checksum file that names a path outside the archive is refused before any
// member is opened: it is the shape a "verify then extract" importer is tricked
// by.
func TestParseChecksumsRefusesUnsafePaths(t *testing.T) {
	members := map[string][]byte{
		"bundle.json": []byte(`{}`),
		"checksums.sha256": []byte(
			"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  ../../etc/passwd\n"),
	}
	err := readerOf(t, zipOf(t, members)).VerifyChecksums()
	if !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("want a checksum mismatch, got %v", err)
	}
	if !strings.Contains(err.Error(), "unsafe path") {
		t.Errorf("the error should name the unsafe path, got %v", err)
	}
}

func TestParseChecksumsRejectsMalformedLines(t *testing.T) {
	for name, body := range map[string]string{
		"short digest": "abc  bundle.json\n",
		"no path":      strings.Repeat("a", 64) + "\n",
		"not hex":      strings.Repeat("z", 64) + "  bundle.json\n",
		"empty":        "\n\n",
	} {
		t.Run(name, func(t *testing.T) {
			members := map[string][]byte{
				"bundle.json":      []byte(`{}`),
				"checksums.sha256": []byte(body),
			}
			err := readerOf(t, zipOf(t, members)).VerifyChecksums()
			if !errors.Is(err, ErrChecksumMismatch) {
				t.Fatalf("want a checksum mismatch, got %v", err)
			}
		})
	}
}

// Comments and CRLF are what sha256sum output acquires in transit; neither
// should make a valid archive unreadable.
func TestParseChecksumsToleratesCommentsAndCRLF(t *testing.T) {
	members := map[string][]byte{"bundle.json": []byte(`{}`)}
	body := "# generated by breno\r\n" + string(checksumFile(members))
	members["checksums.sha256"] = []byte(strings.ReplaceAll(body, "\n", "\r\n"))
	if err := readerOf(t, zipOf(t, members)).VerifyChecksums(); err != nil {
		t.Fatalf("comments and CRLF are not corruption: %v", err)
	}
}

func TestReadAllRefusesMissingMember(t *testing.T) {
	r := readerOf(t, zipOf(t, map[string][]byte{"a.md": []byte("x")}))
	if _, err := r.ReadAll("b.md"); err == nil {
		t.Fatal("reading a member that is not there should be an error")
	}
}

func TestSafeMemberName(t *testing.T) {
	for _, tc := range []struct {
		in    string
		clean string
		ok    bool
	}{
		{"notes/a.md", "notes/a.md", true},
		{"notes\\a.md", "notes/a.md", true},
		{"./notes/a.md", "notes/a.md", true},
		{"notes/../b.md", "b.md", true},
		{"../b.md", "", false},
		{"/etc/passwd", "", false},
		{"C:/x.md", "", false},
		{"", "", false},
		{".", "", false},
		{"..", "", false},
	} {
		got, ok := safeMemberName(tc.in)
		if ok != tc.ok || got != tc.clean {
			t.Errorf("safeMemberName(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.clean, tc.ok)
		}
	}
}

// An upload's filename is a claim by the caller. Only its last segment is kept,
// so a caller cannot name a file "../../etc/passwd" and have it indexed as one.
func TestSafeEntryNameKeepsOneSegment(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"vault.zip", "vault.zip"},
		{"../../etc/passwd", "passwd"},
		{`C:\Users\me\notes.zip`, "notes.zip"},
		{"/tmp/x.zip", "x.zip"},
		{"", ""},
		{".", ""},
		{"..", ""},
		{"  spaced.zip  ", "spaced.zip"},
	} {
		if got := SafeEntryName(tc.in); got != tc.want {
			t.Errorf("SafeEntryName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestIsZip(t *testing.T) {
	if !IsZip(zipOf(t, map[string][]byte{"a": []byte("x")})) {
		t.Error("a real zip should be recognised")
	}
	for _, notZip := range [][]byte{nil, []byte("PK"), []byte("hello"), []byte("PK\x03\x04x")[:3]} {
		if IsZip(notZip) {
			t.Errorf("%q should not be recognised as a zip", notZip)
		}
	}
}
