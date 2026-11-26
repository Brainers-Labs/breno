package integration

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/application/services"
	"company-brain/api/internal/approvals"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/interfaces/mcp/mcptest"
	"company-brain/api/internal/interfaces/mcp/registry"
	"company-brain/api/internal/interfaces/mcp/server"
	mcpTools "company-brain/api/internal/interfaces/mcp/tools"
	"company-brain/api/internal/interfaces/mcp/transport"
	"company-brain/api/internal/metering"
	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

// mcpEndpoint is the full MCP stack over HTTP against the read-access
// fixture: real token service, real tools (search/fetch/list/sources,
// ask, export, capture), the shared read rule underneath.
type mcpEndpoint struct {
	f      *readAccessFixture
	s      *readAccessStack
	url    string
	tokens *platform.MCPTokenService
	reg    *registry.ToolRegistry
	srv    *server.Server
	apSvc  *approvals.Service
}

func newMCPEndpoint(t *testing.T) *mcpEndpoint {
	t.Helper()
	f := seedReadAccess(t)
	dedupeCleanup(t, f)
	t.Cleanup(func() {
		_, _ = f.pool.Exec(context.Background(), `DELETE FROM mcp_access_tokens WHERE org_id = $1`, f.org)
	})
	s := buildReadAccessStack(f)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ingest := newIngestionForTest(t, f.pool)
	ingest.SetReadAccess(s.checker)
	links := services.NewCaptureService(postgres.NewDocumentRepository(f.client), postgres.NewEvidenceRepository(f.client),
		postgres.NewProcessingJobRepository(f.client), metering.NewService(nil), nil, log)
	links.SetReadAccess(s.checker)
	drafts, apSvc := newCaptureDraftService(t, f, ingest)
	deps := mcpTools.KnowledgeDeps{Knowledge: s.knowledge, Answer: s.answer, Portability: s.port, Access: s.checker,
		Audit: s.audit, Log: log, Capture: &mcpTools.Capture{Links: links, Role: mcpTools.MemberRoleFromDB(f.pool),
			Drafts: drafts}}
	reg := registry.NewToolRegistry()
	mcpTools.RegisterKnowledgeTools(reg, deps)
	srv := server.NewServer(reg, log)
	srv.SetResources(mcpTools.DocumentResources{Deps: deps})
	tokens := platform.NewMCPTokenService(f.client)
	h := transport.NewStreamableHTTP(srv, tokens, transport.StreamableOptions{
		ResourceMetadataURL: "https://api.test/.well-known/oauth-protected-resource", Log: log})
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return &mcpEndpoint{f: f, s: s, url: ts.URL, tokens: tokens, reg: reg, srv: srv, apSvc: apSvc}
}

func (e *mcpEndpoint) token(t *testing.T, user uuid.UUID, scopes ...string) string {
	t.Helper()
	tok, err := e.tokens.CreateToken(context.Background(), e.f.org, user, "test", scopes, 0)
	if err != nil {
		t.Fatalf("mint token: %v", err)
	}
	return tok.Token
}

// TestMCPStreamable_ScopeMatrix drives a scripted client through every scope
// combination: initialize → initialized → tools/list → tools/call for each
// visible tool → an out-of-scope call → DELETE.
func TestMCPStreamable_ScopeMatrix(t *testing.T) {
	e := newMCPEndpoint(t)
	f := e.f
	readTools := []string{"fetch", "list_documents", "list_sources", "read_document", "search"}
	cases := []struct {
		scopes []string
		tools  []string
		denied string
	}{
		{[]string{"read"}, readTools, "capture_note"},
		{[]string{"ask"}, []string{"ask_knowledge"}, "search"},
		{[]string{"export"}, []string{"export_knowledge"}, "fetch"},
		{[]string{"write"}, []string{"capture_confirm", "capture_note", "capture_url"}, "list_documents"},
		{[]string{"read", "ask", "export", "write"}, append(append([]string{}, readTools...), "ask_knowledge", "capture_confirm", "capture_note", "capture_url", "export_knowledge"), ""},
	}
	args := map[string]interface{}{
		"search":           map[string]interface{}{"query": "Zebra"},
		"fetch":            map[string]interface{}{"id": f.docNormal.String()},
		"read_document":    map[string]interface{}{"document_id": f.docNormal.String()},
		"list_documents":   map[string]interface{}{"limit": 5},
		"list_sources":     map[string]interface{}{},
		"ask_knowledge":    map[string]interface{}{"question": "Zebra"},
		"export_knowledge": map[string]interface{}{},
		"capture_note":     map[string]interface{}{"title": "MCP note", "content": "Captured over MCP " + uuid.NewString()},
		// Seeded below as an existing readable capture: a duplicate, no fetch.
		"capture_url": map[string]interface{}{"url": "https://93.184.216.34/mcp-existing"},
	}
	mustExec(t, orgScope(f.org), f.pool, `UPDATE documents SET source_url = 'https://93.184.216.34/mcp-existing' WHERE id = $1`, f.docNormal)

	for _, sse := range []bool{false, true} {
		for _, tc := range cases {
			name := strings.Join(tc.scopes, "+")
			c := &mcptest.Client{URL: e.url, Token: e.token(t, f.granted, tc.scopes...), SSE: sse}
			if _, err := c.Initialize("2025-06-18"); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			names, err := c.ToolNames()
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			want := append([]string{}, tc.tools...)
			sort.Strings(want)
			if strings.Join(names, ",") != strings.Join(want, ",") {
				t.Errorf("%s: tools/list = %v, want %v", name, names, want)
			}
			for _, tool := range tc.tools {
				if tool == "capture_confirm" {
					// Needs a live draft_id from capture_note; the two-phase
					// path is covered by TestMCPCaptureDrafts_TwoPhases.
					continue
				}
				res, err := c.CallTool(tool, args[tool])
				if err != nil {
					t.Fatalf("%s %s: %v", name, tool, err)
				}
				if res.IsError {
					t.Errorf("%s %s: isError: %s", name, tool, res.Text)
				}
			}
			if tc.denied != "" {
				res, err := c.CallTool(tc.denied, args[tc.denied])
				if err != nil || !res.IsError || !strings.Contains(res.Text, "scope") {
					t.Errorf("%s: out-of-scope %s: %+v %v", name, tc.denied, res, err)
				}
			}
			if del, _ := c.Close(); del.Status != http.StatusNoContent {
				t.Errorf("%s: DELETE %d", name, del.Status)
			}
			if resp, _ := c.Request("tools/list", nil); resp.Status != http.StatusNotFound {
				t.Errorf("%s: request after DELETE: %d, want 404", name, resp.Status)
			}
		}
	}
}

// TestMCPStreamable_ReadRule: confidential, restricted-space and private
// items are absent from search, fetch, list and resources for a token
// without access — and present for one with it.
func TestMCPStreamable_ReadRule(t *testing.T) {
	e := newMCPEndpoint(t)
	f := e.f
	for _, u := range []uuid.UUID{f.plain, f.granted, f.admin} {
		c := &mcptest.Client{URL: e.url, Token: e.token(t, u, "read")}
		if _, err := c.Initialize("2025-06-18"); err != nil {
			t.Fatal(err)
		}
		res, err := c.CallTool("search", map[string]interface{}{"query": "Zebra", "limit": 20})
		if err != nil || res.IsError {
			t.Fatalf("search: %+v %v", res, err)
		}
		var sr struct {
			Results []struct {
				ID, Title, URL, Text string
			} `json:"results"`
		}
		if err := json.Unmarshal([]byte(res.Text), &sr); err != nil {
			t.Fatalf("search result shape: %v (%s)", err, res.Text)
		}
		got := map[string]bool{}
		for _, r := range sr.Results {
			got[r.ID] = true
			if r.Title == "" || r.URL == "" {
				t.Errorf("search result without title/url: %+v", r)
			}
		}
		f.expectDocs(t, "mcp search", u, got)
		if got[f.docPriv.String()] != (u == f.granted) {
			t.Errorf("mcp search: private item present=%v for %s", got[f.docPriv.String()], f.name(u))
		}

		// fetch: readable items return text with provenance; others are
		// "not found", indistinguishable from a missing id.
		for _, d := range []struct {
			id       uuid.UUID
			mark     string
			readable bool
		}{
			{f.docNormal, markNormal, true},
			{f.docConf, markConf, u != f.plain},
			{f.docS, markSpace, u != f.plain},
			{f.docPriv, markPriv, u == f.granted},
			{uuid.New(), "", false},
		} {
			res, err := c.CallTool("fetch", map[string]interface{}{"id": d.id.String()})
			if err != nil {
				t.Fatal(err)
			}
			if d.readable {
				var fr struct {
					ID, Title, Text, URL string
					Metadata             map[string]interface{}
				}
				_ = json.Unmarshal([]byte(res.Text), &fr)
				if res.IsError || !strings.Contains(fr.Text, d.mark) || fr.URL == "" || fr.Metadata == nil {
					t.Errorf("fetch %s for %s: %s", d.mark, f.name(u), res.Text)
				}
			} else if !res.IsError || !strings.Contains(res.Text, "not found") || strings.Contains(res.Text, "MARK") {
				t.Errorf("fetch of unreadable %s for %s leaked: %s", d.id, f.name(u), res.Text)
			}
		}

		lst, _ := c.CallTool("list_documents", map[string]interface{}{"limit": 100})
		for _, title := range []string{"Confidential Title", "Space Title"} {
			if strings.Contains(lst.Text, title) != (u != f.plain) {
				t.Errorf("list_documents %q present=%v for %s", title, strings.Contains(lst.Text, title), f.name(u))
			}
		}
		if strings.Contains(lst.Text, "Private Title") != (u == f.granted) {
			t.Errorf("list_documents private item for %s", f.name(u))
		}

		// Resources: list and read follow the same rule.
		rl, _ := c.Request("resources/list", map[string]interface{}{})
		if strings.Contains(string(rl.Body), f.docConf.String()) != (u != f.plain) {
			t.Errorf("resources/list confidential for %s: %s", f.name(u), rl.Body)
		}
		rr, _ := c.Request("resources/read", map[string]interface{}{"uri": "breno://document/" + f.docConf.String()})
		if (rr.Message.Error == nil) != (u != f.plain) || (u == f.plain && strings.Contains(string(rr.Body), markConf)) {
			t.Errorf("resources/read confidential for %s: %s", f.name(u), rr.Body)
		}
		_, _ = c.Close()
	}
}

// TestMCPStreamable_CaptureOwnershipAndDuplicates: capture needs the write
// scope, creates items owned by the token's user with the requested
// visibility, reports duplicates, and refuses viewers.
func TestMCPStreamable_CaptureOwnershipAndDuplicates(t *testing.T) {
	e := newMCPEndpoint(t)
	f := e.f
	// The captured row is read back under the org that owns it: under
	// forced row-level security an unscoped read cannot see it.
	ctx := orgScope(f.org)
	c := &mcptest.Client{URL: e.url, Token: e.token(t, f.plain, "write", "read")}
	if _, err := c.Initialize("2025-06-18"); err != nil {
		t.Fatal(err)
	}
	body := "Quarterly okapi plan " + uuid.NewString()
	res, err := c.CallTool("capture_note", map[string]interface{}{"title": "Okapi plan", "content": body, "visibility": "private"})
	if err != nil || res.IsError {
		t.Fatalf("capture_note: %+v %v", res, err)
	}
	var proposed struct {
		DraftID string `json:"draft_id"`
	}
	_ = json.Unmarshal([]byte(res.Text), &proposed)
	if proposed.DraftID == "" {
		t.Fatalf("capture_note did not return a draft: %s", res.Text)
	}
	res, err = c.CallTool("capture_confirm", map[string]interface{}{"draft_id": proposed.DraftID})
	if err != nil || res.IsError {
		t.Fatalf("capture_confirm: %+v %v", res, err)
	}
	var out struct {
		ID         string `json:"id"`
		Duplicate  bool   `json:"duplicate"`
		Visibility string `json:"visibility"`
	}
	_ = json.Unmarshal([]byte(res.Text), &out)
	if out.ID == "" || out.Duplicate || out.Visibility != "private" {
		t.Fatalf("capture_confirm result: %s", res.Text)
	}
	var owner, vis, srcType string
	if err := f.pool.QueryRow(ctx, `SELECT COALESCE(created_by::text,''), visibility, COALESCE(source_type,'') FROM documents WHERE id = $1`, out.ID).
		Scan(&owner, &vis, &srcType); err != nil {
		t.Fatal(err)
	}
	if owner != f.plain.String() || vis != "private" || srcType != "note" {
		t.Errorf("captured row: owner=%s vis=%s type=%s", owner, vis, srcType)
	}
	// The owner can fetch it; another member cannot (private).
	if r, _ := c.CallTool("fetch", map[string]interface{}{"id": out.ID}); r.IsError || !strings.Contains(r.Text, "okapi") {
		t.Errorf("owner fetch of captured note: %s", r.Text)
	}
	other := &mcptest.Client{URL: e.url, Token: e.token(t, f.granted, "read")}
	if _, err := other.Initialize("2025-06-18"); err != nil {
		t.Fatal(err)
	}
	if r, _ := other.CallTool("fetch", map[string]interface{}{"id": out.ID}); !r.IsError {
		t.Errorf("another member fetched a private capture: %s", r.Text)
	}

	// Same note again → a fresh draft, and confirming it dedupes to the first item.
	res, _ = c.CallTool("capture_note", map[string]interface{}{"title": "Okapi plan", "content": body, "visibility": "private"})
	var repeat struct {
		DraftID string `json:"draft_id"`
	}
	_ = json.Unmarshal([]byte(res.Text), &repeat)
	if repeat.DraftID == "" {
		t.Fatalf("repeat capture_note did not return a draft: %s", res.Text)
	}
	res, _ = c.CallTool("capture_confirm", map[string]interface{}{"draft_id": repeat.DraftID})
	var dup struct {
		ID        string `json:"id"`
		Duplicate bool   `json:"duplicate"`
	}
	_ = json.Unmarshal([]byte(res.Text), &dup)
	if !dup.Duplicate || dup.ID != out.ID {
		t.Errorf("repeat capture: %s (first %s)", res.Text, out.ID)
	}

	// A read-only token cannot capture.
	ro := &mcptest.Client{URL: e.url, Token: e.token(t, f.plain, "read")}
	if _, err := ro.Initialize("2025-06-18"); err != nil {
		t.Fatal(err)
	}
	if r, _ := ro.CallTool("capture_note", map[string]interface{}{"title": "x", "content": "y"}); !r.IsError || !strings.Contains(r.Text, "write") {
		t.Errorf("read-only token captured: %+v", r)
	}

	// A viewer with a write token is refused (as on REST).
	tok := e.token(t, f.plain, "write")
	mustExec(t, context.Background(), f.pool, `UPDATE organization_members SET role = 'viewer' WHERE org_id = $1 AND user_id = $2`, f.org, f.plain)
	v := &mcptest.Client{URL: e.url, Token: tok}
	if _, err := v.Initialize("2025-06-18"); err != nil {
		t.Fatal(err)
	}
	if r, _ := v.CallTool("capture_note", map[string]interface{}{"title": "x", "content": "viewer " + uuid.NewString()}); !r.IsError || !strings.Contains(r.Text, "iewer") {
		t.Errorf("viewer captured: %+v", r)
	}

	// Membership removal: the token is rejected with a 401 challenge.
	mustExec(t, context.Background(), f.pool, `UPDATE organization_members SET deleted_at = NOW() WHERE org_id = $1 AND user_id = $2`, f.org, f.plain)
	resp, _ := v.Request("tools/list", nil)
	if resp.Status != http.StatusUnauthorized || !strings.Contains(resp.Header.Get("WWW-Authenticate"), "invalid_token") {
		t.Errorf("removed member's token: %d %q", resp.Status, resp.Header.Get("WWW-Authenticate"))
	}
}

// TestMCPInternalRPC_NoSimulatedTools: the session-JWT transport (/mcp/rpc,
// what the CLI's legacy path and internal clients use) serves only the real
// allow-listed tools — the old demo tools are unreachable.
func TestMCPInternalRPC_NoSimulatedTools(t *testing.T) {
	e := newMCPEndpoint(t)
	f := e.f
	rpc := transport.NewSSETransport(e.srv)
	do := func(body string) map[string]interface{} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/mcp/rpc", strings.NewReader(body))
		req = req.WithContext(types.ToContext(req.Context(), &types.RequestContext{Identity: &types.Identity{UserID: f.plain, OrganizationID: f.org}}))
		rec := httptest.NewRecorder()
		rpc.HandleRPC(rec, req)
		var out map[string]interface{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}
	list := do(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	raw, _ := json.Marshal(list)
	for _, demo := range []string{"query_knowledge", "graph_summary", "graph_impact", "reason", "plan", "workflow_list", "generate_report", "audit", "history", "publish"} {
		if strings.Contains(string(raw), `"name":"`+demo+`"`) {
			t.Errorf("demo tool %s listed on /mcp/rpc", demo)
		}
		call := do(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"` + demo + `","arguments":{}}}`)
		if call["error"] == nil {
			t.Errorf("demo tool %s callable on /mcp/rpc: %v", demo, call)
		}
	}
	if !strings.Contains(string(raw), `"name":"search"`) {
		t.Errorf("real tools missing on /mcp/rpc: %s", raw)
	}
	// No simulated content anywhere: real search for the session user
	// honours the read rule (plain cannot see the confidential marker).
	res := do(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"search","arguments":{"query":"Zebra"}}}`)
	b, _ := json.Marshal(res)
	if strings.Contains(string(b), "Simulated") || strings.Contains(string(b), "policy.pdf") || strings.Contains(string(b), f.docConf.String()) {
		t.Errorf("/mcp/rpc search leaked or simulated: %s", b)
	}
	for _, m := range []string{"resources/list", "prompts/list"} {
		r := do(`{"jsonrpc":"2.0","id":4,"method":"` + m + `"}`)
		b, _ := json.Marshal(r)
		if strings.Contains(string(b), "organization://") || strings.Contains(string(b), "Compliance") {
			t.Errorf("%s serves demo content: %s", m, b)
		}
	}
}
