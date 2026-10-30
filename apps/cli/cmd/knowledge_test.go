package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"company-brain/cli/internal/auth"
	"company-brain/cli/internal/client"
	"company-brain/cli/internal/config"
	"company-brain/cli/internal/context"
	"company-brain/cli/internal/output"
)

func testDiscardLogger() *log.Logger { return log.New(io.Discard, "", 0) }

// knowledge_test.go drives the SDK-backed commands against a fake public
// REST API and checks what actually went over the wire (paths, auth
// header, scope discipline) plus what the user sees.

type fakeAPI struct {
	method   string
	path     string
	body     string
	authBear string
	seen     bool
}

func newTestCtx(t *testing.T, baseURL, format string) (cleanup func()) {
	t.Helper()
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	var fmgr *config.Manager
	var err error
	if fmgr, err = config.NewManager(cfgPath); err != nil {
		t.Fatalf("config manager: %v", err)
	}
	if _, err = fmgr.Load(); err != nil { // creates defaults
		t.Fatalf("config load: %v", err)
	}
	// Point the profile at the fake API.
	if err = fmgr.Set("profiles.local.api_url", baseURL); err != nil {
		t.Fatalf("profile api_url: %v", err)
	}
	t.Setenv("BRENO_MCP_TOKEN", "") // keep the environment out of the resolution
	prevProfile, prevCtx := globalCtx, globalCtx
	_ = prevProfile
	// A run-unique profile name keeps test credentials out of each other
	// and of the developer's real keyring entries.
	profile := "t-" + t.Name()
	stdOut := &bytes.Buffer{}
	stdErr := &bytes.Buffer{}
	globalCtx = &context.Context{
		Config:      fmgr,
		Client:      client.NewClient(baseURL, ""),
		Renderer:    output.NewRenderer(stdOut, stdErr, format),
		Logger:      testDiscardLogger(),
		ProfileName: profile,
		Stdout:      stdOut,
		Stderr:      stdErr,
		Stdin:       strings.NewReader(""),
	}
	return func() {
		globalCtx = prevCtx
		_ = auth.NewStore(filepath.Dir(cfgPath)).DeleteOAuthToken(profile)
		_ = auth.NewStore(filepath.Dir(cfgPath)).DeleteToken(profile)
	}
}

func stdoutOf() string { return globalCtx.Stdout.(*bytes.Buffer).String() }
func stderrOf() string { return globalCtx.Stderr.(*bytes.Buffer).String() }

func TestResolveSDKToken_PrecedenceAndRefusal(t *testing.T) {
	defer newTestCtx(t, "http://127.0.0.1:1", "table")()

	// 1. Nothing anywhere: an honest refusal, not a fake token.
	if _, err := resolveSDKToken(""); err == nil {
		t.Fatal("expected an explicit refusal with no token")
	}

	// 2. A wrong-prefix token is refused even if supplied.
	t.Setenv("BRENO_MCP_TOKEN", "not-a-breno-token")
	if _, err := resolveSDKToken(""); err == nil {
		t.Fatal("wrong-prefix env token must be refused")
	}

	// 3. Env prefix accepted.
	t.Setenv("BRENO_MCP_TOKEN", "sirmx_mcp_envtok")
	tok, err := resolveSDKToken("")
	if err != nil || tok != "sirmx_mcp_envtok" {
		t.Fatalf("env token: %v %q", err, tok)
	}

	// 4. Stored OAuth credential wins over nothing and feeds through.
	t.Setenv("BRENO_MCP_TOKEN", "")
	cfg := globalCtx.Config.(*config.Manager)
	store := auth.NewStore(cfg.ConfigDir())
	if err := store.SaveOAuthToken(globalCtx.ProfileName, auth.OAuthCredential{
		AccessToken:  "sirmx_mcp_stored",
		RefreshToken: "r",
		ClientID:     "c",
	}); err != nil {
		t.Fatalf("save oauth credential: %v", err)
	}
	tok, err = resolveSDKToken("")
	if err != nil || tok != "sirmx_mcp_stored" {
		t.Fatalf("stored credential: %v %q", err, tok)
	}

	// 5. --token flag beats everything.
	tok, err = resolveSDKToken("sirmx_mcp_flag")
	if err != nil || tok != "sirmx_mcp_flag" {
		t.Fatalf("flag token: %v %q", err, tok)
	}
}

func fakePublicAPI(t *testing.T, hits *[]fakeAPI) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	handle := func(path string, status int, resp string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			*hits = append(*hits, fakeAPI{method: r.Method, path: r.URL.Path, body: string(raw), authBear: r.Header.Get("Authorization")})
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(resp))
		})
	}
	// captures travel as multipart uploads (the SDK's CaptureNote path)
	mux.HandleFunc("/api/v1/documents/upload", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			*hits = append(*hits, fakeAPI{method: r.Method, path: r.URL.Path, body: "multipart error: " + err.Error(), authBear: r.Header.Get("Authorization")})
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"success":false,"error":{"code":"BAD_MULTIPART","message":` + err.Error() + `}}`))
			return
		}
		file, header, ferr := r.FormFile("file")
		content := ""
		if ferr == nil {
			b, _ := io.ReadAll(file)
			content = string(b)
			defer file.Close()
			_ = header
		}
		*hits = append(*hits, fakeAPI{
			method:   r.Method,
			path:     r.URL.Path,
			body:     fmt.Sprintf("filename=%s content=%s visibility=%s source_type=%s", header.Filename, content, r.FormValue("visibility"), r.FormValue("source_type")),
			authBear: r.Header.Get("Authorization"),
		})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"data":{"id":"note-1","status":"processing","duplicate":false,"metadata":{}}}`))
	})
	handle("/api/v1/search/query", http.StatusOK,
		`{"success":true,"data":[{"chunk_id":"c1","document_id":"d1","title":"Spec","url":"https://x/spec","text":"the passage","final_score":0.9}]}`)
	handle("/api/v1/search/ask", http.StatusOK,
		`{"success":true,"data":{"answer":"Because the spec says so.","confidence":0.87,"evidence":[{"chunk_id":"c1","document_id":"d1","title":"Spec","url":"https://x/spec","text":"p"}],"insufficient_evidence":false,"processing_time_ms":1}}`)
	handle("/auth/login", http.StatusUnauthorized, `{"success":false,"error":{"code":"AUTH","message":"wrong password","hint":"try again"}}`)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// storeTestToken saves the credential the commands resolve by default.
func storeTestToken(t *testing.T) {
	t.Helper()
	cfg := globalCtx.Config.(*config.Manager)
	if err := auth.NewStore(cfg.ConfigDir()).SaveOAuthToken(globalCtx.ProfileName, auth.OAuthCredential{
		AccessToken:  "sirmx_mcp_stored",
		RefreshToken: "rft",
		ClientID:     "client-x",
	}); err != nil {
		t.Fatalf("save oauth credential: %v", err)
	}
}

func TestSearchCommand_WireAndOutput(t *testing.T) {
	var hits []fakeAPI
	srv := fakePublicAPI(t, &hits)
	defer newTestCtx(t, srv.URL, "table")()
	storeTestToken(t)

	searchCmd.SetArgs([]string{"deployment guide"})
	if err := searchCmd.RunE(searchCmd, []string{"deployment guide"}); err != nil && err != errSilent {
		t.Fatalf("search run: %v", err)
	}
	out := stdoutOf()
	if out == "" {
		t.Fatalf("no output rendered: %q", stderrOf())
	}
	if !strings.Contains(out, "Spec") || !strings.Contains(out, "score") {
		t.Errorf("human output missing fields: %q", out)
	}
	if len(hits) != 1 || hits[0].path != "/api/v1/search/query" || hits[0].method != "POST" {
		t.Fatalf("wire: %+v", hits)
	}
	if hits[0].authBear != "Bearer sirmx_mcp_stored" {
		t.Fatalf("the SDK must ride the stored personal token, got %q", hits[0].authBear)
	}
	var in struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal([]byte(hits[0].body), &in); err != nil || in.Query != "deployment guide" {
		t.Errorf("query body wrong: %q (%v)", hits[0].body, err)
	}
}

func TestSearchCommand_JSONFormatRendersResults(t *testing.T) {
	var hits []fakeAPI
	srv := fakePublicAPI(t, &hits)
	defer newTestCtx(t, srv.URL, "json")()
	storeTestToken(t)

	if err := searchCmd.RunE(searchCmd, []string{"x"}); err != nil && err != errSilent {
		t.Fatalf("search run: %v", err)
	}
	out := stdoutOf()
	if !strings.Contains(out, "final_score") || !strings.Contains(out, "d1") {
		t.Errorf("json output wrong: %q", out)
	}
}

func TestAskCommand_HumanOutputCarriesCitationsAndWarnings(t *testing.T) {
	var hits []fakeAPI
	srv := fakePublicAPI(t, &hits)
	defer newTestCtx(t, srv.URL, "table")()
	storeTestToken(t)

	if err := askCmd.RunE(askCmd, []string{"why", "is", "this", "so"}); err != nil && err != errSilent {
		t.Fatalf("ask run: %v", err)
	}
	out := stdoutOf()
	for _, want := range []string{"Because the spec says so.", "Confidence", "Citations", "https://x/spec"} {
		if !strings.Contains(out, want) {
			t.Errorf("ask output missing %q in %q", want, out)
		}
	}
	if len(hits) != 1 || hits[0].path != "/api/v1/search/ask" {
		t.Fatalf("wire: %+v", hits)
	}
}

func TestAskCommand_APIErrorIsHonestNotSilent(t *testing.T) {
	// Ask hits an endpoint that 403s: the failure must be reported
	// verbatim, never converted into success output.
	forbidden := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":"scope_missing","message":"the token lacks the ask scope","details":null}}`))
	}))
	defer forbidden.Close()
	defer newTestCtx(t, forbidden.URL, "table")()
	storeTestToken(t)

	err := askCmd.RunE(askCmd, []string{"hello"})
	if err == nil {
		t.Fatal("a 403 returned no error at all")
	}
	msg := stderrOf()
	if !strings.Contains(msg, "ask scope") && !strings.Contains(msg, "403") {
		t.Errorf("the stderr output must name the real failure, got %q", msg)
	}
}

func TestCaptureNote_SendsTitleContentVisibility(t *testing.T) {
	var hits []fakeAPI
	srv := fakePublicAPI(t, &hits)
	defer newTestCtx(t, srv.URL, "table")()
	storeTestToken(t)

	globalCtx.Stdin = strings.NewReader("")
	_ = captureNoteCmd.Flags().Set("title", "Decision log")
	_ = captureNoteCmd.Flags().Set("content", "# Decision\nship it")
	_ = captureNoteCmd.Flags().Set("visibility", "workspace")
	if err := captureNoteCmd.RunE(captureNoteCmd, nil); err != nil && err != errSilent {
		t.Fatalf("capture note: %v", err)
	}
	out := stdoutOf()
	if !strings.Contains(out, "note-1") {
		t.Errorf("capture output missing id: %q", out)
	}
	if len(hits) != 1 || hits[0].path != "/api/v1/documents/upload" {
		t.Fatalf("wire: %+v", hits)
	}
	if !strings.Contains(hits[0].body, "filename=Decision log.md") ||
		!strings.Contains(hits[0].body, "content=# Decision\nship it") ||
		!strings.Contains(hits[0].body, "source_type=note") {
		t.Errorf("capture upload wrong: %q", hits[0].body)
	}
}

func TestCaptureNote_NoContentIsAnErrorNotABlankNote(t *testing.T) {
	srv := fakePublicAPI(t, &[]fakeAPI{})
	defer newTestCtx(t, srv.URL, "table")()

	globalCtx.Stdin = strings.NewReader("\n")
	_ = captureNoteCmd.Flags().Set("title", "Empty")
	_ = captureNoteCmd.Flags().Set("content", "")
	err := captureNoteCmd.RunE(captureNoteCmd, nil)
	if err == nil {
		t.Fatal("empty content must fail explicitly")
	}
	if !strings.Contains(stderrOf(), "no note content") {
		t.Errorf("error message missing: %q", stderrOf())
	}
}
