package cmd

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUpdateCommand_NoReleaseIsHonest(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/Brainers-Labs/breno/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Not Found"}`))
	})
	mux.HandleFunc("/repos/Brainers-Labs/breno/releases", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[]`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	defer newTestCtx(t, srv.URL, "table")()

	prevBase, prevRepo := githubAPIBase, githubRepo
	githubAPIBase, githubRepo = srv.URL, "Brainers-Labs/breno"
	defer func() { githubAPIBase, githubRepo = prevBase, prevRepo }()

	err := updateCmd.RunE(updateCmd, nil)
	if err != nil && err != errSilent {
		t.Fatalf("update: %v", err)
	}
	out := stdoutOf()
	if !strings.Contains(out, "No releases") {
		t.Errorf("a 404 must be reported as no-release, got %q", out)
	}
}

func TestUpdateCommand_NewerReleaseReported(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/org/breno/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v9.9.9","html_url":"https://github.com/org/breno/releases/tag/v9.9.9","prerelease":false}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	defer newTestCtx(t, srv.URL, "table")()

	prevBase, prevRepo := githubAPIBase, githubRepo
	githubAPIBase, githubRepo = srv.URL, "org/breno"
	defer func() { githubAPIBase, githubRepo = prevBase, prevRepo }()

	if err := updateCmd.RunE(updateCmd, nil); err != nil && err != errSilent {
		t.Fatalf("update: %v", err)
	}
	out := stdoutOf()
	for _, want := range []string{"v9.9.9", "releases/tag/v9.9.9", "replace the installed"} {
		if !strings.Contains(out, want) {
			t.Errorf("update output missing %q in %q", want, out)
		}
	}
}

func TestUpdateCommand_PrereleaseOnlyIsNotCalledNoRelease(t *testing.T) {
	mux := http.NewServeMux()
	// /releases/latest ignores pre-releases; a repo whose only release is a
	// beta answers 404 here and update must not call that "no releases".
	mux.HandleFunc("/repos/org/breno/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Not Found"}`))
	})
	mux.HandleFunc("/repos/org/breno/releases", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"tag_name":"v2.0.0-beta1","html_url":"https://github.com/org/breno/releases/tag/v2.0.0-beta1","prerelease":true}]`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	defer newTestCtx(t, srv.URL, "table")()

	prevBase, prevRepo := githubAPIBase, githubRepo
	githubAPIBase, githubRepo = srv.URL, "org/breno"
	defer func() { githubAPIBase, githubRepo = prevBase, prevRepo }()

	if err := updateCmd.RunE(updateCmd, nil); err != nil && err != errSilent {
		t.Fatalf("update: %v", err)
	}
	out := stdoutOf()
	for _, want := range []string{"pre-release", "v2.0.0-beta1", "releases/tag/v2.0.0-beta1"} {
		if !strings.Contains(out, want) {
			t.Errorf("update output missing %q in %q", want, out)
		}
	}
}

func TestUpdateCommand_SameVersionSaysUpToDate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/org/breno/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v` + Version + `","html_url":"https://github.com/org/breno/releases/tag/x"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	defer newTestCtx(t, srv.URL, "table")()

	prevBase, prevRepo := githubAPIBase, githubRepo
	githubAPIBase, githubRepo = srv.URL, "org/breno"
	defer func() { githubAPIBase, githubRepo = prevBase, prevRepo }()

	if err := updateCmd.RunE(updateCmd, nil); err != nil && err != errSilent {
		t.Fatalf("update: %v", err)
	}
	if !strings.Contains(stdoutOf(), "up to date") {
		t.Errorf("same version must say up to date, got %q", stdoutOf())
	}
}
