package services

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestParseGitHubURL(t *testing.T) {
	cases := []struct {
		url  string
		ok   bool
		kind ghKind
		want string // owner/repo|ref|path|number|gist
	}{
		{"https://github.com/octocat/Hello-World", true, ghRepo, "octocat/Hello-World|||"},
		{"https://github.com/octocat/Hello-World/", true, ghRepo, "octocat/Hello-World|||"},
		{"https://github.com/octocat/Hello-World.git", true, ghRepo, "octocat/Hello-World|||"},
		{"https://github.com/octocat/Hello-World/tree/main/docs/guide", true, ghTree, "octocat/Hello-World|main|docs/guide|"},
		{"https://github.com/octocat/Hello-World/blob/master/src/a b.go", true, ghBlob, "octocat/Hello-World|master|src/a b.go|"},
		{"https://github.com/octocat/Hello-World/issues/12", true, ghIssue, "octocat/Hello-World|||12"},
		{"https://github.com/octocat/Hello-World/pull/7", true, ghIssue, "octocat/Hello-World|||7"},
		{"https://gist.github.com/octocat/6cad326836d38bd3a7ae", true, ghGist, "||||6cad326836d38bd3a7ae"},
		{"https://gist.github.com/6cad326836d38bd3a7ae", true, ghGist, "||||6cad326836d38bd3a7ae"},
		// Pages that are not repository content stay with the ordinary reader.
		{"https://github.com/", false, 0, ""},
		{"https://github.com/octocat", false, 0, ""},
		{"https://github.com/features/copilot", false, 0, ""},
		{"https://github.com/marketplace/actions", false, 0, ""},
		{"https://github.com/octocat/Hello-World/issues", false, 0, ""},
		{"https://github.com/octocat/Hello-World/issues/abc", false, 0, ""},
		{"https://github.com/octocat/Hello-World/actions", false, 0, ""},
		{"https://example.com/octocat/Hello-World", false, 0, ""},
		{"https://notgithub.com/octocat/Hello-World", false, 0, ""},
		{"https://gist.github.com/", false, 0, ""},
	}
	for _, c := range cases {
		got, ok := parseGitHubURL(mustURL(t, c.url))
		if ok != c.ok {
			t.Errorf("%s: ok=%v, want %v", c.url, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		if got.kind != c.kind {
			t.Errorf("%s: kind=%v, want %v", c.url, got.kind, c.kind)
		}
		s := got.owner
		if got.repo != "" {
			s += "/" + got.repo
		}
		s += "|" + got.ref + "|" + got.path + "|" + got.number
		if got.gistID != "" {
			s += "|" + got.gistID
		}
		if s != c.want {
			t.Errorf("%s: parsed %q, want %q", c.url, s, c.want)
		}
	}
}

// fakeGitHub serves the API and raw hosts from one server.
func fakeGitHub(t *testing.T, calls *atomic.Int32, auth *atomic.Value) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/acme/widget", func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if auth != nil {
			auth.Store(r.Header.Get("Authorization"))
		}
		w.Write([]byte(`{"full_name":"acme/widget","description":"A widget toolkit","default_branch":"main","language":"Go","topics":["ui","widgets"],"stargazers_count":42,"license":{"name":"MIT License"}}`))
	})
	mux.HandleFunc("/repos/acme/widget/readme", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("# Widget\n\nWidget builds dashboards from data sources."))
	})
	mux.HandleFunc("/repos/acme/widget/git/trees/main", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tree":[
			{"path":"README.md","type":"blob"},{"path":"go.mod","type":"blob"},
			{"path":"docs","type":"tree"},{"path":"docs/design.md","type":"blob"},
			{"path":"logo.png","type":"blob"},{"path":"src/main.go","type":"blob"}]}`))
	})
	mux.HandleFunc("/acme/widget/main/go.mod", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("module example.com/widget\n\ngo 1.22\n"))
	})
	mux.HandleFunc("/acme/widget/main/docs/design.md", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("Design: widgets are composed of panels."))
	})
	mux.HandleFunc("/acme/widget/main/src/main.go", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("package main\n\nfunc main() {}\n"))
	})
	mux.HandleFunc("/acme/widget/main/logo.png", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte{0x89, 'P', 'N', 'G', 0xff, 0xfe, 0x00})
	})
	mux.HandleFunc("/repos/acme/widget/issues/3", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"title":"Panels flicker","body":"They flicker on resize.","state":"open","user":{"login":"ada"},"labels":[{"name":"bug"}]}`))
	})
	mux.HandleFunc("/repos/acme/widget/issues/3/comments", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"body":"Reproduced on Linux.","user":{"login":"grace"}}]`))
	})
	mux.HandleFunc("/gists/abcdef0123456789", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"description":"Notes on caching","owner":{"login":"ada"},"files":{"cache.md":{"filename":"cache.md","content":"Use a TTL."}}}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func ghTestService(t *testing.T, srv *httptest.Server) *CaptureService {
	svc, _, _, _ := linkTestService(t, srv)
	svc.githubAPI, svc.githubRaw = srv.URL, srv.URL
	return svc
}

func TestFetchGitHubRepo_ReadsReadmeFilesAndKeyDocs(t *testing.T) {
	var calls atomic.Int32
	srv := fakeGitHub(t, &calls, nil)
	svc := ghTestService(t, srv)

	text, title, err := svc.fetchGitHub(t.Context(), ghTarget{kind: ghRepo, owner: "acme", repo: "widget"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"A widget toolkit", "Main language: Go", "License: MIT License", "Topics: ui, widgets",
		"Widget builds dashboards",       // the README
		"src/main.go",                    // the file listing
		"module example.com/widget",      // go.mod
		"widgets are composed of panels", // docs/design.md
	} {
		if !strings.Contains(text, want) {
			t.Errorf("capture is missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "package main") {
		t.Error("source files are listed, not copied wholesale")
	}
	if !strings.Contains(title, "acme/widget") || !strings.Contains(title, "A widget toolkit") {
		t.Errorf("title = %q", title)
	}
}

func TestFetchGitHubFile_ReturnsTheFileText(t *testing.T) {
	var calls atomic.Int32
	svc := ghTestService(t, fakeGitHub(t, &calls, nil))
	text, title, err := svc.fetchGitHub(t.Context(), ghTarget{kind: ghBlob, owner: "acme", repo: "widget", ref: "main", path: "src/main.go"})
	if err != nil || !strings.Contains(text, "func main()") {
		t.Fatalf("err=%v text=%q", err, text)
	}
	if !strings.Contains(title, "src/main.go") {
		t.Errorf("title = %q", title)
	}
}

func TestFetchGitHubFile_BinaryIsAClearError(t *testing.T) {
	var calls atomic.Int32
	svc := ghTestService(t, fakeGitHub(t, &calls, nil))
	_, _, err := svc.fetchGitHub(t.Context(), ghTarget{kind: ghBlob, owner: "acme", repo: "widget", ref: "main", path: "logo.png"})
	if err == nil || !strings.Contains(err.Error(), "binary") {
		t.Fatalf("err = %v, want a binary-file message", err)
	}
}

func TestFetchGitHub_IssueAndGist(t *testing.T) {
	var calls atomic.Int32
	svc := ghTestService(t, fakeGitHub(t, &calls, nil))

	text, title, err := svc.fetchGitHub(t.Context(), ghTarget{kind: ghIssue, owner: "acme", repo: "widget", number: "3"})
	if err != nil || !strings.Contains(text, "Panels flicker") || !strings.Contains(text, "Reproduced on Linux.") || !strings.Contains(text, "Labels: bug") {
		t.Fatalf("issue: err=%v text=%q", err, text)
	}
	if !strings.Contains(title, "#3") {
		t.Errorf("issue title = %q", title)
	}

	text, title, err = svc.fetchGitHub(t.Context(), ghTarget{kind: ghGist, gistID: "abcdef0123456789"})
	if err != nil || !strings.Contains(text, "Use a TTL.") || !strings.Contains(text, "cache.md") {
		t.Fatalf("gist: err=%v text=%q", err, text)
	}
	if title != "Gist: Notes on caching" {
		t.Errorf("gist title = %q", title)
	}
}

func TestFetchGitHub_MissingRepoSaysNotFoundOrPrivate(t *testing.T) {
	var calls atomic.Int32
	svc := ghTestService(t, fakeGitHub(t, &calls, nil))
	_, _, err := svc.fetchGitHub(t.Context(), ghTarget{kind: ghRepo, owner: "acme", repo: "nope"})
	if err == nil || !strings.Contains(err.Error(), "not found, or it is private") {
		t.Fatalf("err = %v", err)
	}
}

// A token lifts GitHub's anonymous rate limit, and goes only to the API host.
func TestFetchGitHub_TokenIsSentToTheAPIHostOnly(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "secret-token")
	var calls atomic.Int32
	var auth atomic.Value
	var rawAuth atomic.Value
	srv := fakeGitHub(t, &calls, &auth)
	rawSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawAuth.Store(r.Header.Get("Authorization"))
		w.Write([]byte("raw text"))
	}))
	defer rawSrv.Close()
	svc := ghTestService(t, srv)
	svc.githubRaw = rawSrv.URL

	if _, _, err := svc.fetchGitHub(t.Context(), ghTarget{kind: ghRepo, owner: "acme", repo: "widget"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := auth.Load().(string); got != "Bearer secret-token" {
		t.Errorf("API call Authorization = %q, want the bearer token", got)
	}
	if got, _ := rawAuth.Load().(string); got != "" {
		t.Errorf("raw host received an Authorization header: %q", got)
	}
}

func TestPickKeyFiles(t *testing.T) {
	got := pickKeyFiles([]string{"README.md", "src/a.go", "docs/guide/deep.md", "docs/intro.md", "go.mod", "CONTRIBUTING.md", "logo.png", "LICENSE"})
	want := []string{"CONTRIBUTING.md", "go.mod", "docs/intro.md", "docs/guide/deep.md"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("pickKeyFiles = %v, want %v", got, want)
	}
}
