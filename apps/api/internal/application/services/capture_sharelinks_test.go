package services

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRewriteShareLink(t *testing.T) {
	cases := []struct {
		in, want string
		title    bool
	}{
		{"https://docs.google.com/document/d/ABC123/edit?usp=sharing", "https://docs.google.com/document/d/ABC123/export?format=txt", true},
		{"https://docs.google.com/presentation/d/ABC123/edit#slide=id.p", "https://docs.google.com/presentation/d/ABC123/export?format=txt", true},
		{"https://docs.google.com/spreadsheets/d/ABC123/edit#gid=77", "https://docs.google.com/spreadsheets/d/ABC123/export?format=csv&gid=77", false},
		{"https://docs.google.com/spreadsheets/d/ABC123/edit?gid=5", "https://docs.google.com/spreadsheets/d/ABC123/export?format=csv&gid=5", false},
		{"https://drive.google.com/file/d/FILE9/view?usp=sharing", "https://drive.google.com/uc?export=download&id=FILE9", false},
		{"https://drive.google.com/open?id=FILE9", "https://drive.google.com/uc?export=download&id=FILE9", false},
		{"https://www.dropbox.com/s/abc/report.pdf?dl=0", "https://www.dropbox.com/s/abc/report.pdf?dl=1", false},
		// Not share links: left alone.
		{"https://docs.google.com/forms/d/e/xyz/viewform", "", false},
		{"https://docs.google.com/document/d/e/2PACX/pub", "", false},
		{"https://example.com/document/d/ABC/edit", "", false},
		{"https://www.dropbox.com/home", "", false},
	}
	for _, c := range cases {
		got, title := rewriteShareLink(mustURL(t, c.in))
		if got != c.want || (c.want != "" && title != c.title) {
			t.Errorf("%s\n got  %q (title=%v)\n want %q (title=%v)", c.in, got, title, c.want, c.title)
		}
	}
}

func TestFirstLine(t *testing.T) {
	if got := firstLine("\n\n  # Quarterly plan \nbody"); got != "Quarterly plan" {
		t.Errorf("firstLine = %q", got)
	}
	if got := firstLine(strings.Repeat("a", 300)); len([]rune(got)) != 121 {
		t.Errorf("a long first line must be shortened, got %d runes", len([]rune(got)))
	}
	if firstLine("  \n \n") != "" {
		t.Error("blank text has no title")
	}
}

// A shared document that needs a sign-in is reported as such, not captured as
// a login page.
func TestFetchLink_SignInRequiredIsAClearError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	svc, _, _, _ := linkTestService(t, srv)
	_, err := svc.fetchLink(t.Context(), srv.URL+"/private", "org")
	if err == nil || !strings.Contains(err.Error(), "needs a sign-in") {
		t.Fatalf("err = %v", err)
	}
}
