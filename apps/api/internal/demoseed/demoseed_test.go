package demoseed

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestNotesAreEmbeddedAndNonEmpty(t *testing.T) {
	notes, err := Notes()
	if err != nil || len(notes) < 10 {
		t.Fatalf("notes = %d, err = %v", len(notes), err)
	}
	for _, n := range notes {
		if !strings.HasSuffix(n.Filename, ".md") || len(strings.TrimSpace(string(n.Body))) < 40 {
			t.Errorf("note %q is empty or not markdown", n.Filename)
		}
	}
}

// Seed writes only through the token it is given, to the one upload endpoint.
func TestSeedUploadsEveryNoteWithTheGivenToken(t *testing.T) {
	var mu sync.Mutex
	var auths, paths, files []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseMultipartForm(1 << 20)
		_, h, _ := r.FormFile("file")
		mu.Lock()
		auths = append(auths, r.Header.Get("Authorization"))
		paths = append(paths, r.URL.Path)
		if h != nil {
			files = append(files, h.Filename)
		}
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	notes, _ := Notes()
	n, err := Seed(context.Background(), nil, srv.URL, "tok-A")
	if err != nil || n != len(notes) {
		t.Fatalf("Seed = %d, %v; want %d", n, err, len(notes))
	}
	for i := range auths {
		if auths[i] != "Bearer tok-A" || paths[i] != "/api/v1/documents/upload" {
			t.Fatalf("request %d: auth=%q path=%q", i, auths[i], paths[i])
		}
	}
	if len(files) != len(notes) {
		t.Fatalf("uploaded %d files, want %d", len(files), len(notes))
	}
}

func TestSeedRefusesWithoutATokenAndStopsOnARefusal(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	if _, err := Seed(context.Background(), nil, srv.URL, "  "); err == nil || calls != 0 {
		t.Fatalf("empty token: err=%v calls=%d", err, calls)
	}
	n, err := Seed(context.Background(), nil, srv.URL, "tok")
	if err == nil || n != 0 || calls != 1 {
		t.Fatalf("403: n=%d err=%v calls=%d, want 0, error, 1 (no retry of a refusal)", n, err, calls)
	}
}
