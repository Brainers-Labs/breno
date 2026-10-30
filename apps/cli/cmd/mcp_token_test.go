package cmd

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func ioReadAllLimited(r io.Reader) ([]byte, error) { return io.ReadAll(io.LimitReader(r, 1<<20)) }

// mcp_token_test.go checks the token-management commands against a fake
// API: the one-off session, the wire shape, and honest refusals.

func fakeSessionAPI(t *testing.T, hits *[]fakeAPI, sessionOK bool) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/auth/login", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := ioReadAllLimited(r.Body)
		*hits = append(*hits, fakeAPI{method: r.Method, path: r.URL.Path, body: string(raw), authBear: r.Header.Get("Authorization")})
		if !sessionOK {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"error":{"code":"AUTH","message":"nope"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"access_token":"sess_tok","refresh_token":"","org_id":"o1","role":"member"}}`))
	})
	mux.HandleFunc("/api/v1/mcp/tokens", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := ioReadAllLimited(r.Body)
		*hits = append(*hits, fakeAPI{method: r.Method, path: r.URL.Path, body: string(raw), authBear: r.Header.Get("Authorization")})
		switch r.Method {
		case http.MethodPost:
			if r.Header.Get("Authorization") != "Bearer sess_tok" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_, _ = w.Write([]byte(`{"token":{"id":"tok-1","name":"CI","scopes":["read","ask"],"token":"sirmx_mcp_newvalue"}}`))
		default:
			if r.Header.Get("Authorization") != "Bearer sess_tok" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_, _ = w.Write([]byte(`{"tokens":[{"id":"tok-1","name":"CI","scopes":["read","ask"],"created_at":"2026-10-28T00:00:00Z"}]}`))
		}
	})
	mux.HandleFunc("/api/v1/mcp/tokens/", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := ioReadAllLimited(r.Body)
		*hits = append(*hits, fakeAPI{method: r.Method, path: r.URL.Path, body: string(raw), authBear: r.Header.Get("Authorization")})
		_, _ = w.Write([]byte(`{"revoked":true}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestMCPTokenList_WithSessionToken(t *testing.T) {
	var hits []fakeAPI
	srv := fakeSessionAPI(t, &hits, true)
	defer newTestCtx(t, srv.URL, "table")()

	_ = mcpTokenListCmd.Flags().Set("session-token", "sess_tok")
	if err := mcpTokenListCmd.RunE(mcpTokenListCmd, nil); err != nil && err != errSilent {
		t.Fatalf("list: %v", err)
	}
	out := stdoutOf()
	if !strings.Contains(out, "tok-1") || !strings.Contains(out, "read,ask") {
		t.Errorf("list output wrong: %q", out)
	}
	if len(hits) != 1 || hits[0].authBear != "Bearer sess_tok" {
		t.Fatalf("wire: %+v", hits)
	}
}

func TestMCPTokenCreate_OneOffSessionLoginThenCreate(t *testing.T) {
	var hits []fakeAPI
	srv := fakeSessionAPI(t, &hits, true)
	defer newTestCtx(t, srv.URL, "table")()

	globalCtx.Stdin = strings.NewReader("hunter2\n")
	_ = mcpTokenCreateCmd.Flags().Set("email", "a@b.co")
	_ = mcpTokenCreateCmd.Flags().Set("password-stdin", "true")
	_ = mcpTokenCreateCmd.Flags().Set("session-token", "")
	_ = mcpTokenCreateCmd.Flags().Set("name", "CI")
	_ = mcpTokenCreateCmd.Flags().Set("scopes", "read,ask")
	if err := mcpTokenCreateCmd.RunE(mcpTokenCreateCmd, nil); err != nil && err != errSilent {
		t.Fatalf("create: %v", err)
	}
	out := stdoutOf()
	if !strings.Contains(out, "sirmx_mcp_newvalue") || !strings.Contains(out, "not recoverable") {
		t.Errorf("create output should surface the one-time token: %q", out)
	}
	if len(hits) != 2 || hits[0].path != "/auth/login" || hits[1].path != "/api/v1/mcp/tokens" {
		t.Fatalf("wire: %+v", hits)
	}
	if !strings.Contains(hits[0].body, "a@b.co") {
		t.Errorf("login should carry the email: %q", hits[0].body)
	}
	if hits[1].authBear != "Bearer sess_tok" {
		t.Errorf("create must ride the one-off session, got %q", hits[1].authBear)
	}
	var in map[string]interface{}
	if err := json.Unmarshal([]byte(hits[1].body), &in); err != nil || in["name"] != "CI" {
		t.Errorf("create body wrong: %q (%v)", hits[1].body, err)
	}
	// The session token must not linger in the client.
	if globalCtx.Client.GetToken() != "" {
		t.Errorf("session token leaked into the client after the command: %q", globalCtx.Client.GetToken())
	}
}

func TestMCPTokenCreate_RefusedLoginSurfaces(t *testing.T) {
	var hits []fakeAPI
	srv := fakeSessionAPI(t, &hits, false)
	defer newTestCtx(t, srv.URL, "table")()

	globalCtx.Stdin = strings.NewReader("bad\n")
	_ = mcpTokenCreateCmd.Flags().Set("email", "a@b.co")
	_ = mcpTokenCreateCmd.Flags().Set("password-stdin", "true")
	_ = mcpTokenCreateCmd.Flags().Set("name", "CI")
	_ = mcpTokenCreateCmd.Flags().Set("scopes", "read")
	err := mcpTokenCreateCmd.RunE(mcpTokenCreateCmd, nil)
	if err == nil {
		t.Fatal("a refused login must fail the command")
	}
	if !strings.Contains(stderrOf(), "wrong password") && !strings.Contains(stderrOf(), "session login failed") {
		t.Errorf("honest error expected, got %q", stderrOf())
	}
}

func TestMCPTokenRevoke_DELETEsTheRightThing(t *testing.T) {
	var hits []fakeAPI
	srv := fakeSessionAPI(t, &hits, true)
	defer newTestCtx(t, srv.URL, "table")()

	_ = mcpTokenRevokeCmd.Flags().Set("session-token", "sess_tok")
	if err := mcpTokenRevokeCmd.RunE(mcpTokenRevokeCmd, []string{"tok-1"}); err != nil && err != errSilent {
		t.Fatalf("revoke: %v", err)
	}
	if len(hits) != 1 || hits[0].method != "DELETE" || hits[0].path != "/api/v1/mcp/tokens/tok-1" {
		t.Fatalf("wire: %+v", hits)
	}
	if !strings.Contains(stdoutOf(), "revoked") {
		t.Errorf("output: %q", stdoutOf())
	}
}

func TestMCPTokenCommands_NoSessionIsAnHonestRefusal(t *testing.T) {
	defer newTestCtx(t, "http://127.0.0.1:1", "table")()
	_ = mcpTokenListCmd.Flags().Set("session-token", "")
	_ = mcpTokenCreateCmd.Flags().Set("session-token", "")
	if err := mcpTokenListCmd.RunE(mcpTokenListCmd, nil); err == nil {
		t.Fatal("listing without any session material must fail explicitly")
	}
	if !strings.Contains(stderrOf(), "workspace session") {
		t.Errorf("refusal should explain how to proceed, got %q", stderrOf())
	}
}
