package normalization

import (
	"io"
	"testing"
	"time"

	"company-brain/api/internal/connector/domain"
)

func readAll(t *testing.T, r io.Reader) string {
	t.Helper()
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("failed to read source content: %v", err)
	}
	return string(b)
}

func TestNormalizer_DocumentToSource(t *testing.T) {
	n := NewNormalizer()
	doc := &domain.CanonicalDocument{Title: "My/Doc:Name", ContentType: "markdown", Size: 123, Content: "hello"}

	src := n.DocumentToSource("org-1", doc, "notion")

	if src.OrgID != "org-1" {
		t.Errorf("OrgID = %q, want org-1", src.OrgID)
	}
	if src.Filename != "My_Doc_Name" {
		t.Errorf("Filename = %q, want sanitized My_Doc_Name", src.Filename)
	}
	if src.ContentType != "text/markdown" {
		t.Errorf("ContentType = %q, want text/markdown", src.ContentType)
	}
	if src.Source != "notion" {
		t.Errorf("Source = %q, want notion", src.Source)
	}
	if got := readAll(t, src.Reader); got != "hello" {
		t.Errorf("Reader content = %q, want hello", got)
	}
}

func TestNormalizer_MessageToSource(t *testing.T) {
	n := NewNormalizer()
	ts := time.Date(2026, 7, 20, 12, 0, 0, 0, time.UTC)
	msg := &domain.CanonicalMessage{Timestamp: ts, AuthorName: "Ada", Content: "hi", ExternalID: "msg1"}

	src := n.MessageToSource("org-1", msg, "slack")

	if src.Filename != "message_msg1.txt" {
		t.Errorf("Filename = %q, want message_msg1.txt", src.Filename)
	}
	want := "[2026-07-20T12:00:00Z] Ada: hi"
	if got := readAll(t, src.Reader); got != want {
		t.Errorf("Reader content = %q, want %q", got, want)
	}
}

func TestNormalizer_WikiPageToSource(t *testing.T) {
	n := NewNormalizer()
	page := &domain.CanonicalWikiPage{Title: "Runbook", Content: "steps here"}

	src := n.WikiPageToSource("org-1", page, "confluence")

	if src.Filename != "Runbook.md" {
		t.Errorf("Filename = %q, want Runbook.md", src.Filename)
	}
	if src.ContentType != "text/markdown" {
		t.Errorf("ContentType = %q, want text/markdown", src.ContentType)
	}
	want := "# Runbook\n\nsteps here"
	if got := readAll(t, src.Reader); got != want {
		t.Errorf("Reader content = %q, want %q", got, want)
	}
}

func TestNormalizer_IssueToSource(t *testing.T) {
	n := NewNormalizer()
	issue := &domain.CanonicalIssue{Title: "Bug", Status: "Open", Priority: "High", Description: "it's broken", ExternalID: "ISS-1"}

	src := n.IssueToSource("org-1", issue, "jira")

	if src.Filename != "issue_ISS-1.md" {
		t.Errorf("Filename = %q, want issue_ISS-1.md", src.Filename)
	}
	want := "# Bug\n\nStatus: Open\nPriority: High\n\nit's broken"
	if got := readAll(t, src.Reader); got != want {
		t.Errorf("Reader content = %q, want %q", got, want)
	}
}

func TestNormalizer_CommitToSource(t *testing.T) {
	n := NewNormalizer()
	ts := time.Date(2026, 7, 20, 12, 0, 0, 0, time.UTC)
	commit := &domain.CanonicalCommit{
		SHA: "abcdef1234567890", Message: "fix bug", AuthorName: "Ada",
		AuthorEmail: "ada@example.com", Branch: "main", Repository: "org/repo", Timestamp: ts,
	}

	src := n.CommitToSource("org-1", commit, "github")

	if src.Filename != "commit_abcdef12.txt" {
		t.Errorf("Filename = %q, want commit_abcdef12.txt (8-char short SHA)", src.Filename)
	}
}

// CanonicalCommit.SHA has no minimum-length guarantee at the type level —
// a malformed webhook payload or a provider bug could hand this a short or
// empty SHA, and commit.SHA[:8] panics rather than errors for anything
// under 8 characters. Locks in the fix (a length-aware truncation) rather
// than the crash.
func TestNormalizer_CommitToSource_ShortSHADoesNotPanic(t *testing.T) {
	n := NewNormalizer()
	cases := []string{"", "a", "abc1234"} // empty, 1 char, 7 chars — all under 8
	for _, sha := range cases {
		t.Run(sha, func(t *testing.T) {
			commit := &domain.CanonicalCommit{SHA: sha, Message: "m", Timestamp: time.Now()}
			src := n.CommitToSource("org-1", commit, "github")
			if src == nil {
				t.Fatal("expected a non-nil source even for a short SHA")
			}
		})
	}
}

func TestSanitizeFilename(t *testing.T) {
	cases := map[string]string{
		"normal name":     "normal name",
		"a/b\\c:d*e?f\"g": "a_b_c_d_e_f_g",
		"":                "",
	}
	for in, want := range cases {
		if got := sanitizeFilename(in); got != want {
			t.Errorf("sanitizeFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolveContentType(t *testing.T) {
	cases := map[string]string{
		"markdown":  "text/markdown",
		"MD":        "text/markdown",
		"pdf":       "application/pdf",
		"docx":      "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		"something": "text/plain",
		"":          "text/plain",
	}
	for in, want := range cases {
		if got := resolveContentType(in); got != want {
			t.Errorf("resolveContentType(%q) = %q, want %q", in, got, want)
		}
	}
}
