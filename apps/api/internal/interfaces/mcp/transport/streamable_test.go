package transport

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/interfaces/mcp/mcptest"
	"company-brain/api/internal/interfaces/mcp/registry"
	"company-brain/api/internal/interfaces/mcp/server"
	"github.com/google/uuid"
)

type fakeVerifier map[string]*platform.MCPTokenIdentity

func (f fakeVerifier) VerifyToken(_ context.Context, raw string) (*platform.MCPTokenIdentity, error) {
	if id, ok := f[raw]; ok {
		return id, nil
	}
	return nil, platform.ErrMCPTokenInvalid
}

const metaURL = "https://api.test/.well-known/oauth-protected-resource"

func newTestEndpoint(t *testing.T, slow time.Duration) (*httptest.Server, fakeVerifier, *int32) {
	t.Helper()
	var orgSeen int32
	reg := registry.NewToolRegistry()
	reg.RegisterTool("search", "", nil, func(ctx context.Context, _ map[string]interface{}) (interface{}, error) {
		if _, err := server.OrgFromContext(ctx); err == nil {
			atomic.AddInt32(&orgSeen, 1)
		}
		time.Sleep(slow)
		return `{"results":[]}`, nil
	})
	reg.RegisterTool("fetch", "", nil, func(context.Context, map[string]interface{}) (interface{}, error) {
		return nil, errors.New("document not found")
	})
	reg.RegisterTool("capture_note", "", nil, func(context.Context, map[string]interface{}) (interface{}, error) { return "ok", nil })
	org := uuid.New()
	v := fakeVerifier{
		"tok-read":  {OrgID: org, UserID: uuid.New(), Scopes: []string{"read"}},
		"tok-write": {OrgID: org, UserID: uuid.New(), Scopes: []string{"write"}},
		"tok-none":  {OrgID: org, UserID: uuid.New(), Scopes: nil},
	}
	h := NewStreamableHTTP(server.NewServer(reg, nil), v, StreamableOptions{
		Codec:               NewSessionCodec([]byte("secret"), time.Hour),
		AllowedOrigins:      []string{"https://app.test"},
		ResourceMetadataURL: metaURL,
		KeepAlive:           20 * time.Millisecond,
	})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv, v, &orgSeen
}

func TestStreamable_AuthChallenge(t *testing.T) {
	srv, _, _ := newTestEndpoint(t, 0)
	for _, tc := range []struct {
		token, method, wantErr string
	}{
		{"", http.MethodPost, ""},
		{"", http.MethodGet, ""},
		{"wrong", http.MethodPost, `error="invalid_token"`},
	} {
		c := &mcptest.Client{URL: srv.URL, Token: tc.token}
		resp, err := c.Do(tc.method, []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
		if err != nil {
			t.Fatal(err)
		}
		if resp.Status != http.StatusUnauthorized {
			t.Fatalf("%s token=%q: status %d, want 401", tc.method, tc.token, resp.Status)
		}
		wa := resp.Header.Get("WWW-Authenticate")
		if !strings.HasPrefix(wa, "Bearer ") || !strings.Contains(wa, `resource_metadata="`+metaURL+`"`) || !strings.Contains(wa, tc.wantErr) {
			t.Errorf("WWW-Authenticate = %q", wa)
		}
	}
}

func TestStreamable_OriginValidation(t *testing.T) {
	srv, _, _ := newTestEndpoint(t, 0)
	evil := &mcptest.Client{URL: srv.URL, Token: "tok-read", Origin: "http://evil.example"}
	resp, _ := evil.Do(http.MethodPost, []byte(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	if resp.Status != http.StatusForbidden {
		t.Fatalf("foreign origin: status %d, want 403", resp.Status)
	}
	// Rejected before authentication: no token needed to be refused.
	evil.Token = ""
	if resp, _ := evil.Do(http.MethodPost, nil); resp.Status != http.StatusForbidden {
		t.Errorf("foreign origin without token: %d", resp.Status)
	}
	ok := &mcptest.Client{URL: srv.URL, Token: "tok-read", Origin: "https://app.test/"}
	if _, err := ok.Initialize("2025-06-18"); err != nil {
		t.Errorf("allowed origin refused: %v", err)
	}
}

func TestStreamable_FullSessionLifecycle(t *testing.T) {
	srv, _, orgSeen := newTestEndpoint(t, 0)
	for _, sse := range []bool{false, true} {
		c := &mcptest.Client{URL: srv.URL, Token: "tok-read", SSE: sse}
		init, err := c.Initialize("2025-06-18")
		if err != nil {
			t.Fatal(err)
		}
		if c.Version != "2025-06-18" || strings.ContainsAny(c.SessionID, " \t\n") {
			t.Fatalf("version %q session %q", c.Version, c.SessionID)
		}
		if init.Header.Get("Content-Type") != "application/json" {
			t.Errorf("initialize content-type %q", init.Header.Get("Content-Type"))
		}
		names, err := c.ToolNames()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(names, ",") != "fetch,search" {
			t.Errorf("read scope sees %v", names)
		}
		res, err := c.CallTool("search", map[string]interface{}{"query": "x"})
		if err != nil || res.IsError || res.Text != `{"results":[]}` {
			t.Fatalf("search: %+v %v", res, err)
		}
		// Tool failure → isError result, not an RPC error.
		res, err = c.CallTool("fetch", map[string]interface{}{"id": "x"})
		if err != nil || !res.IsError || !strings.Contains(res.Text, "not found") {
			t.Errorf("fetch failure: %+v %v", res, err)
		}
		// Scope missing → isError.
		res, err = c.CallTool("capture_note", nil)
		if err != nil || !res.IsError {
			t.Errorf("capture_note without write: %+v %v", res, err)
		}
		if del, _ := c.Close(); del.Status != http.StatusNoContent {
			t.Fatalf("DELETE: %d", del.Status)
		}
		// The ended session is gone.
		if resp, _ := c.Request("tools/list", nil); resp.Status != http.StatusNotFound {
			t.Errorf("after DELETE: status %d, want 404", resp.Status)
		}
	}
	if atomic.LoadInt32(orgSeen) == 0 {
		t.Error("tools did not run with the token's tenant in context")
	}
}

func TestStreamable_SSEToolCallWithKeepAlive(t *testing.T) {
	srv, _, _ := newTestEndpoint(t, 80*time.Millisecond)
	c := &mcptest.Client{URL: srv.URL, Token: "tok-read", SSE: true}
	if _, err := c.Initialize("2025-06-18"); err != nil {
		t.Fatal(err)
	}
	resp, err := c.Request("tools/call", map[string]interface{}{"name": "search", "arguments": map[string]interface{}{}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("content-type %q", resp.Header.Get("Content-Type"))
	}
	if !strings.Contains(string(resp.Body), ": keep-alive") || !strings.Contains(string(resp.Body), "event: message") {
		t.Errorf("SSE body: %s", resp.Body)
	}
	if resp.Message == nil || resp.Message.Error != nil {
		t.Errorf("SSE response not decoded: %s", resp.Body)
	}
}

func TestStreamable_SessionRequired(t *testing.T) {
	srv, v, _ := newTestEndpoint(t, 0)
	c := &mcptest.Client{URL: srv.URL, Token: "tok-read"}
	if resp, _ := c.Request("tools/list", nil); resp.Status != http.StatusBadRequest {
		t.Errorf("no session: %d, want 400", resp.Status)
	}
	c.SessionID = "forged.session"
	if resp, _ := c.Request("tools/list", nil); resp.Status != http.StatusNotFound {
		t.Errorf("forged session: %d, want 404", resp.Status)
	}
	// A session id is bound to its user: another token cannot use it.
	if _, err := c.Initialize("2025-06-18"); err != nil {
		t.Fatal(err)
	}
	other := &mcptest.Client{URL: srv.URL, Token: "tok-write", SessionID: c.SessionID, Version: c.Version}
	if resp, _ := other.Request("tools/list", nil); resp.Status != http.StatusNotFound {
		t.Errorf("session reused by another user: %d, want 404", resp.Status)
	}
	_ = v
	// A token with no scope reaches no tool (never "unrestricted").
	none := &mcptest.Client{URL: srv.URL, Token: "tok-none"}
	if _, err := none.Initialize("2025-06-18"); err != nil {
		t.Fatal(err)
	}
	if names, _ := none.ToolNames(); len(names) != 0 {
		t.Errorf("scope-less token sees %v", names)
	}
}

func TestStreamable_VersionHeaderAndBatching(t *testing.T) {
	srv, _, _ := newTestEndpoint(t, 0)
	batch := []byte(`[{"jsonrpc":"2.0","id":1,"method":"ping"},{"jsonrpc":"2.0","id":2,"method":"tools/list"},{"jsonrpc":"2.0","method":"notifications/initialized"}]`)

	c := &mcptest.Client{URL: srv.URL, Token: "tok-read"}
	if _, err := c.Initialize("2025-06-18"); err != nil {
		t.Fatal(err)
	}
	if resp, _ := c.Do(http.MethodPost, batch); resp.Status != http.StatusBadRequest {
		t.Errorf("batch on 2025-06-18: %d, want 400", resp.Status)
	}
	c.Version = "1999-01-01"
	if resp, _ := c.Request("ping", nil); resp.Status != http.StatusBadRequest {
		t.Errorf("unsupported MCP-Protocol-Version: %d, want 400", resp.Status)
	}

	old := &mcptest.Client{URL: srv.URL, Token: "tok-read"}
	if _, err := old.Initialize("2025-03-26"); err != nil {
		t.Fatal(err)
	}
	if old.Version != "2025-03-26" {
		t.Fatalf("negotiated %q", old.Version)
	}
	resp, _ := old.Do(http.MethodPost, batch)
	if resp.Status != http.StatusOK || len(resp.Batch) != 2 {
		t.Fatalf("batch on 2025-03-26: %d %s", resp.Status, resp.Body)
	}
	// Notifications-only batch → 202.
	if resp, _ := old.Do(http.MethodPost, []byte(`[{"jsonrpc":"2.0","method":"notifications/initialized"}]`)); resp.Status != http.StatusAccepted {
		t.Errorf("notification batch: %d", resp.Status)
	}
	// An old 2024-11-05 client still works; an unknown version gets the latest.
	legacy := &mcptest.Client{URL: srv.URL, Token: "tok-read"}
	if _, err := legacy.Initialize("2024-11-05"); err != nil || legacy.Version != "2024-11-05" {
		t.Errorf("2024-11-05 client: %v %q", err, legacy.Version)
	}
	future := &mcptest.Client{URL: srv.URL, Token: "tok-read"}
	if _, err := future.Initialize("2099-01-01"); err != nil || future.Version != "2025-06-18" {
		t.Errorf("unknown version: %v %q", err, future.Version)
	}
	// initialize inside a batch is refused.
	if resp, _ := old.Do(http.MethodPost, []byte(`[{"jsonrpc":"2.0","id":5,"method":"initialize","params":{}}]`)); len(resp.Batch) != 1 || resp.Batch[0].Error == nil {
		t.Errorf("batched initialize: %s", resp.Body)
	}
}

func TestStreamable_MethodsAndParseErrors(t *testing.T) {
	srv, _, _ := newTestEndpoint(t, 0)
	c := &mcptest.Client{URL: srv.URL, Token: "tok-read"}
	if resp, _ := c.Do(http.MethodGet, nil); resp.Status != http.StatusMethodNotAllowed {
		t.Errorf("GET: %d, want 405", resp.Status)
	}
	if resp, _ := c.Do(http.MethodPut, nil); resp.Status != http.StatusMethodNotAllowed {
		t.Errorf("PUT: %d, want 405", resp.Status)
	}
	if resp, _ := c.Do(http.MethodPost, []byte(`{not json`)); resp.Status != http.StatusBadRequest || resp.Message == nil || resp.Message.Error.Code != -32700 {
		t.Errorf("parse error: %d %s", resp.Status, resp.Body)
	}
	if resp, _ := c.Do(http.MethodDelete, nil); resp.Status != http.StatusBadRequest {
		t.Errorf("DELETE without session: %d", resp.Status)
	}
}
