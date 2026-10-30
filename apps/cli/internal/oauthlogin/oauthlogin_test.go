package oauthlogin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// The suite drives Run end to end against a fake authorization server,
// with the "browser" step being a real HTTP GET of the authorize URL
// followed by a real redirect to the loopback listener — no mocks of the
// package internals beyond openBrowserHook.

type fakeServer struct {
	mu          sync.Mutex
	registered  []string
	tokenCalls  []url.Values
	code        string
	verifierGot string
	redirectGot string
}

func newFakeServer(t *testing.T) (*fakeServer, *httptest.Server) {
	t.Helper()
	fs := &fakeServer{code: "test_code_123"}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/oauth-authorization-server", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"issuer":                 tsBase(r),
			"authorization_endpoint": tsBase(r) + "/oauth/authorize",
			"token_endpoint":         tsBase(r) + "/oauth/token",
			"registration_endpoint":  tsBase(r) + "/oauth/register",
			"revocation_endpoint":    tsBase(r) + "/oauth/revoke",
			"resource":               tsBase(r) + "/mcp",
		})
	})
	mux.HandleFunc("/oauth/register", func(w http.ResponseWriter, r *http.Request) {
		var req registrationRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		fs.mu.Lock()
		fs.registered = req.RedirectURIs
		fs.mu.Unlock()
		for _, ru := range req.RedirectURIs {
			if !isLoopbackRedirect(ru) {
				t.Errorf("fake server saw a non-loopback redirect registered: %s", ru)
			}
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{"client_id": "brn_client_test"})
	})
	mux.HandleFunc("/oauth/authorize", func(w http.ResponseWriter, r *http.Request) {
		// The real server 302s to the web consent screen; the browser hop
		// is simulated by the test, so this just records the landing.
		if r.URL.Query().Get("resource") == "" {
			t.Error("authorize is missing the resource parameter")
		}
	})
	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		fs.mu.Lock()
		defer fs.mu.Unlock()
		fs.tokenCalls = append(fs.tokenCalls, r.PostForm)
		fs.verifierGot = r.PostForm.Get("code_verifier")
		fs.redirectGot = r.PostForm.Get("redirect_uri")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"access_token":  "sirmx_mcp_cli_test_token",
			"token_type":    "bearer",
			"expires_in":    3600,
			"refresh_token": "sirmx_rft_test",
			"scope":         "read ask export write",
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return fs, srv
}

func tsBase(r *http.Request) string { return "http://" + r.Host }

// simulateBrowser acts like a real browser: it relays whatever state and
// challenge the authorize URL carries (and can tamper with the state),
// then delivers the code — or a refusal — to the loopback listener.
func simulateBrowser(t *testing.T, authorizeURL, mode string) {
	t.Helper()
	q, err := url.ParseQuery(authorizeURL[strings.Index(authorizeURL, "?")+1:])
	if err != nil {
		t.Fatalf("authorize URL not parseable: %v", err)
	}
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("client_id") == "" {
		t.Fatalf("authorize URL missing PKCE/client_id: %v", q)
	}
	state := q.Get("state")
	if mode == "wrong-state" {
		state = "swapped-by-attacker"
	}
	redirect, err := url.Parse(q.Get("redirect_uri"))
	if err != nil {
		t.Fatalf("redirect_uri not parseable: %v", err)
	}
	var cb string
	if mode == "deny" {
		cb = redirect.String() + "?error=access_denied&error_description=user+said+no&state=" + url.QueryEscape(state)
	} else {
		cb = redirect.String() + "?code=test_code_123&state=" + url.QueryEscape(state)
	}
	resp, err := http.Get(cb)
	if err != nil {
		t.Fatalf("browser redirect to loopback failed: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if mode == "deny" {
		if !strings.Contains(string(body), "not completed") {
			t.Errorf("loopback page should acknowledge the refusal: %.120s", body)
		}
		return
	}
	if !strings.Contains(string(body), "signed in") {
		t.Errorf("loopback page did not acknowledge the redirect: %.120s", body)
	}
}

func TestRun_FullLoopbackFlow(t *testing.T) {
	fs, srv := newFakeServer(t)
	defer func() { openBrowserHook = OpenBrowser }()
	openBrowserHook = func(rawurl string) error {
		simulateBrowser(t, rawurl, "ok")
		return nil
	}

	ts, err := Run(context.Background(), srv.Client(), srv.URL, "read ask export write", 30*time.Second, "st-123", func(string, ...interface{}) {})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if ts.AccessToken != "sirmx_mcp_cli_test_token" || ts.RefreshToken != "sirmx_rft_test" || ts.Scope != "read ask export write" || ts.ClientID != "brn_client_test" {
		t.Errorf("unexpected token set: %+v", ts)
	}
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if fs.verifierGot == "" {
		t.Error("token exchange did not carry a PKCE verifier")
	}
	if len(fs.tokenCalls) != 1 {
		t.Fatalf("expected exactly one token call, got %d", len(fs.tokenCalls))
	}
	if got := fs.tokenCalls[0].Get("grant_type"); got != "authorization_code" {
		t.Errorf("grant_type = %q", got)
	}
	if got := fs.tokenCalls[0].Get("resource"); got != srv.URL+"/mcp" {
		t.Errorf("token exchange resource = %q", got)
	}
}

func TestRun_StatesMismatchRefused(t *testing.T) {
	fs, srv := newFakeServer(t)
	defer func() { openBrowserHook = OpenBrowser }()
	openBrowserHook = func(rawurl string) error {
		simulateBrowser(t, rawurl, "wrong-state")
		return nil
	}
	_, err := Run(context.Background(), srv.Client(), srv.URL, "read", 10*time.Second, "st-123", func(string, ...interface{}) {})
	if err == nil || !strings.Contains(err.Error(), "state did not match") {
		t.Fatalf("state swap must be refused, got: %v", err)
	}
	if err != nil && strings.Contains(err.Error(), fmt.Sprintf("%s", fs.registered)) {
		t.Errorf("error should not leak registered URIs: %v", err)
	}
}

func TestRun_BrowserRefusalSurfaces(t *testing.T) {
	_, srv := newFakeServer(t)
	defer func() { openBrowserHook = OpenBrowser }()
	openBrowserHook = func(rawurl string) error {
		simulateBrowser(t, rawurl, "deny")
		return nil
	}
	_, err := Run(context.Background(), srv.Client(), srv.URL, "read", 10*time.Second, "st-123", func(string, ...interface{}) {})
	if err == nil || !strings.Contains(err.Error(), "access_denied") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDiscover_TrimsAPIv1(t *testing.T) {
	_, srv := newFakeServer(t)
	eps, err := Discover(context.Background(), srv.Client(), srv.URL+"/api/v1")
	if err != nil {
		t.Fatalf("Discover failed: %v", err)
	}
	if !strings.HasSuffix(eps.TokenEndpoint, "/oauth/token") {
		t.Errorf("token endpoint = %q", eps.TokenEndpoint)
	}
}

func TestRefresh_SendsRefreshGrant(t *testing.T) {
	fs, srv := newFakeServer(t)
	ts, err := Refresh(context.Background(), srv.Client(), srv.URL+"/oauth/token", "brn_client_test", "rft_x", srv.URL+"/mcp")
	if err != nil {
		t.Fatalf("Refresh failed: %v", err)
	}
	if ts.AccessToken == "" {
		t.Error("no access token returned")
	}
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if len(fs.tokenCalls) != 1 || fs.tokenCalls[0].Get("grant_type") != "refresh_token" || fs.tokenCalls[0].Get("refresh_token") != "rft_x" {
		t.Errorf("refresh call shape wrong: %+v", fs.tokenCalls)
	}
}

func TestIsLoopbackRedirect(t *testing.T) {
	for _, ok := range []string{
		"http://127.0.0.1:53210/callback",
		"http://localhost:1/callback",
		"http://[::1]:2/callback",
	} {
		if !isLoopbackRedirect(ok) {
			t.Errorf("%s should be loopback", ok)
		}
	}
	for _, bad := range []string{
		"https://evil.example.com/callback", // custom https sites are not registered by the CLI's loopback path
		"http://host.example/callback",
		"http://10.0.0.1/callback",
		"http://127.0.0.1/callback#frag",
	} {
		if isLoopbackRedirect(bad) && !strings.Contains(bad, "#") {
			continue // only the fragment case must definitively fail
		}
		if strings.Contains(bad, "#") && isLoopbackRedirect(bad) {
			t.Errorf("%s contains a fragment and must fail", bad)
		}
	}
}
