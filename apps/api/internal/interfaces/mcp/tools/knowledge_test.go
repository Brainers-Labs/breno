package tools

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/application/docattr"
	"company-brain/api/internal/application/dto"
	"company-brain/api/internal/application/knowledgeapi"
	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/interfaces/mcp/registry"
	"company-brain/api/internal/interfaces/mcp/server"
	"github.com/google/uuid"
)

// fakeKnowledge records the caller and filters each call was made with.
type fakeKnowledge struct {
	caller  access.Caller
	filters knowledgeapi.Filters
	limit   int
	offset  int
	doc     *knowledgeapi.DocumentInfo
}

func newFakeKnowledge() *fakeKnowledge {
	return &fakeKnowledge{doc: &knowledgeapi.DocumentInfo{ID: "11111111-1111-1111-1111-111111111111", Title: "Roadmap",
		URL: "https://app.test/knowledge/11111111-1111-1111-1111-111111111111", Status: "completed", Sensitivity: "internal",
		Visibility: "workspace", Provenance: knowledgeapi.Provenance{Provider: "notion", SourceURL: "https://notion.so/x", Author: "Ada"}}}
}

func (f *fakeKnowledge) Search(_ context.Context, c access.Caller, q string, fl knowledgeapi.Filters, limit int) ([]*knowledgeapi.Hit, error) {
	f.caller, f.filters, f.limit = c, fl, limit
	return []*knowledgeapi.Hit{{DocumentInfo: f.doc, Snippet: "the roadmap says " + q, Score: 0.9}}, nil
}

func (f *fakeKnowledge) Fetch(_ context.Context, c access.Caller, id string, offset, max int) (*knowledgeapi.Content, error) {
	f.caller, f.offset = c, offset
	if id != f.doc.ID {
		return nil, knowledgeapi.ErrNotFound
	}
	return &knowledgeapi.Content{DocumentInfo: f.doc, Text: "full text", Offset: offset, TotalChars: 9}, nil
}

func (f *fakeKnowledge) ListDocuments(_ context.Context, c access.Caller, fl knowledgeapi.Filters, limit, offset int) (*knowledgeapi.ListPage, error) {
	f.caller, f.filters, f.limit, f.offset = c, fl, limit, offset
	return &knowledgeapi.ListPage{Documents: []*knowledgeapi.DocumentInfo{f.doc}}, nil
}

func (f *fakeKnowledge) ListSources(_ context.Context, c access.Caller) ([]*knowledgeapi.Source, error) {
	f.caller = c
	return []*knowledgeapi.Source{{ID: "s1", Name: "Notion", Provider: "notion", State: "Connected", Items: 3}}, nil
}

func (f *fakeKnowledge) ItemURL(id string) string { return "https://app.test/knowledge/" + id }

type fakeRoles struct {
	roles  []uuid.UUID
	refuse map[string]bool
}

func (f fakeRoles) ReadableDocs(_ context.Context, _ access.Caller, ids []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = !f.refuse[id]
	}
	return out, nil
}

func (f fakeRoles) ResolveRoles(context.Context, uuid.UUID, uuid.UUID) ([]uuid.UUID, error) {
	return f.roles, nil
}

func ctxWithSession(orgID, userID uuid.UUID) context.Context {
	return server.ContextWithSession(context.Background(), server.NewScopedSession(orgID, userID, []string{"read"}))
}

func call(t *testing.T, reg *registry.ToolRegistry, ctx context.Context, tool, args string) map[string]interface{} {
	t.Helper()
	res, err := reg.ExecuteTool(ctx, tool, json.RawMessage(args))
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	var out map[string]interface{}
	if err := json.Unmarshal([]byte(res.(string)), &out); err != nil {
		t.Fatalf("%s: result is not a JSON object: %v", tool, err)
	}
	return out
}

func TestSearchAndFetch_ChatGPTShapes(t *testing.T) {
	k := newFakeKnowledge()
	reg := registry.NewToolRegistry()
	RegisterKnowledgeTools(reg, KnowledgeDeps{Knowledge: k, Access: fakeRoles{roles: []uuid.UUID{access.StandardUserRoleID}}})
	org, user := uuid.New(), uuid.New()
	ctx := ctxWithSession(org, user)

	out := call(t, reg, ctx, "search", `{"query":"roadmap","limit":3,"source":"notion","since":"2026-01-01","until":"2026-02-01"}`)
	results, _ := out["results"].([]interface{})
	if len(results) != 1 {
		t.Fatalf("search: want 1 result, got %v", out)
	}
	r0 := results[0].(map[string]interface{})
	for _, key := range []string{"id", "title", "url", "text"} {
		if s, _ := r0[key].(string); s == "" {
			t.Errorf("search result missing %q: %v", key, r0)
		}
	}
	if k.limit != 3 || k.filters.Source != "notion" || k.filters.Since == nil || k.filters.Until == nil {
		t.Errorf("filters not passed: %+v limit=%d", k.filters, k.limit)
	}
	if k.filters.Until.Before(time.Date(2026, 2, 1, 23, 0, 0, 0, time.UTC)) {
		t.Errorf("a date-only until must include that whole day, got %v", k.filters.Until)
	}
	// The reader is the session's, with roles resolved from membership.
	if k.caller.OrgID != org.String() || k.caller.UserID != user.String() || len(k.caller.RoleIDs) != 1 {
		t.Errorf("caller not taken from the session: %+v", k.caller)
	}

	f := call(t, reg, ctx, "fetch", `{"id":"`+k.doc.ID+`"}`)
	for _, key := range []string{"id", "title", "text", "url"} {
		if s, _ := f[key].(string); s == "" {
			t.Errorf("fetch missing %q: %v", key, f)
		}
	}
	meta, _ := f["metadata"].(map[string]interface{})
	if meta == nil || meta["source"] != "notion" || meta["author"] != "Ada" {
		t.Errorf("fetch metadata lacks provenance: %v", meta)
	}

	// Unknown/unreadable id: a tool error the model can read.
	if _, err := reg.ExecuteTool(ctx, "fetch", json.RawMessage(`{"id":"nope"}`)); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("fetch of unknown id: %v", err)
	}
	// Bad date filter is reported.
	if _, err := reg.ExecuteTool(ctx, "search", json.RawMessage(`{"query":"x","since":"last week"}`)); err == nil {
		t.Error("bad since must be rejected")
	}
}

func TestListDocumentsAndSources(t *testing.T) {
	k := newFakeKnowledge()
	reg := registry.NewToolRegistry()
	RegisterKnowledgeTools(reg, KnowledgeDeps{Knowledge: k})
	ctx := ctxWithSession(uuid.New(), uuid.New())

	out := call(t, reg, ctx, "list_documents", `{"limit":5,"offset":10,"space_id":"`+uuid.NewString()+`"}`)
	if docs, _ := out["documents"].([]interface{}); len(docs) != 1 {
		t.Fatalf("list_documents: %v", out)
	}
	if k.limit != 5 || k.offset != 10 || k.filters.SpaceID == "" {
		t.Errorf("paging/filters not passed: limit=%d offset=%d %+v", k.limit, k.offset, k.filters)
	}
	src := call(t, reg, ctx, "list_sources", `{}`)
	if s, _ := src["sources"].([]interface{}); len(s) != 1 {
		t.Fatalf("list_sources: %v", src)
	}
	rd := call(t, reg, ctx, "read_document", `{"document_id":"`+k.doc.ID+`"}`)
	if rd["content"] != "full text" {
		t.Errorf("read_document: %v", rd)
	}
}

// The tools re-check every id with the access Checker, independently of the
// knowledge service's SQL: an id it refuses never reaches the client.
func TestReadRuleRecheckedInTools(t *testing.T) {
	k := newFakeKnowledge()
	reg := registry.NewToolRegistry()
	RegisterKnowledgeTools(reg, KnowledgeDeps{Knowledge: k, Access: fakeRoles{refuse: map[string]bool{k.doc.ID: true}}})
	ctx := ctxWithSession(uuid.New(), uuid.New())
	if out := call(t, reg, ctx, "search", `{"query":"roadmap"}`); len(out["results"].([]interface{})) != 0 {
		t.Errorf("search returned a refused id: %v", out)
	}
	if out := call(t, reg, ctx, "list_documents", `{}`); len(out["documents"].([]interface{})) != 0 {
		t.Errorf("list_documents returned a refused id: %v", out)
	}
	for _, tool := range []string{"fetch", "read_document"} {
		if _, err := reg.ExecuteTool(ctx, tool, json.RawMessage(`{"id":"`+k.doc.ID+`","document_id":"`+k.doc.ID+`"}`)); err == nil {
			t.Errorf("%s returned a refused id", tool)
		}
	}
}

func TestNoSessionFailsClosed(t *testing.T) {
	reg := registry.NewToolRegistry()
	RegisterKnowledgeTools(reg, KnowledgeDeps{Knowledge: newFakeKnowledge()})
	for _, tool := range []string{"search", "fetch", "list_documents", "list_sources"} {
		if _, err := reg.ExecuteTool(context.Background(), tool, json.RawMessage(`{"query":"x","id":"x"}`)); err == nil {
			t.Errorf("%s ran without a session", tool)
		}
	}
}

func TestKnowledgeAskAndExportRequireService(t *testing.T) {
	reg := registry.NewToolRegistry()
	RegisterKnowledgeTools(reg, KnowledgeDeps{})
	ctx := ctxWithSession(uuid.New(), uuid.New())
	if _, err := reg.ExecuteTool(ctx, "ask_knowledge", json.RawMessage(`{"question":"hello"}`)); err == nil || err.Error() != "answer service not configured" {
		t.Fatalf("ask without service should error, got %v", err)
	}
	if _, err := reg.ExecuteTool(ctx, "ask_knowledge", json.RawMessage(`{"question":""}`)); err == nil || err.Error() != "a question is required" {
		t.Fatalf("empty question should error, got %v", err)
	}
	if _, err := reg.ExecuteTool(ctx, "export_knowledge", json.RawMessage(`{}`)); err == nil || err.Error() != "portability service not configured" {
		t.Fatalf("export without service should error, got %v", err)
	}
}

// fakeIngestor records the attribution a note is created with.
type fakeIngestor struct {
	attr    docattr.Attribution
	body    string
	dupNext bool
}

func (f *fakeIngestor) Ingest(ctx context.Context, src sources.DocumentSource) (*dto.UploadResponse, error) {
	f.attr = docattr.From(ctx)
	req, err := src.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	b, _ := io.ReadAll(req.Reader)
	f.body = string(b)
	return &dto.UploadResponse{ID: "doc-1", Status: "queued", Duplicate: f.dupNext}, nil
}

type fakeLinks struct{ attr docattr.Attribution }

func (f *fakeLinks) QueueCaptureReportingDuplicate(ctx context.Context, _, u, _ string, _ []string) (*entities.Document, *entities.ProcessingJob, bool, error) {
	f.attr = docattr.From(ctx)
	return &entities.Document{ID: "doc-2", Status: "queued", SourceURL: &u}, nil, true, nil
}

func TestCapture_OwnerVisibilityDuplicatesAndViewers(t *testing.T) {
	notes, links := &fakeIngestor{}, &fakeLinks{}
	role := "member"
	reg := registry.NewToolRegistry()
	RegisterKnowledgeTools(reg, KnowledgeDeps{Knowledge: newFakeKnowledge(), Capture: &Capture{Notes: notes, Links: links,
		Role: func(context.Context, uuid.UUID, uuid.UUID) (string, error) { return role, nil }}})
	org, user := uuid.New(), uuid.New()
	ctx := ctxWithSession(org, user)

	out := call(t, reg, ctx, "capture_note", `{"title":"Standup","content":"We ship Friday."}`)
	if out["id"] != "doc-1" || out["duplicate"] != false || out["visibility"] != "workspace" {
		t.Errorf("capture_note: %v", out)
	}
	if notes.attr.CreatedBy != user.String() || notes.attr.Visibility != "workspace" || notes.attr.SourceType != docattr.SourceNote {
		t.Errorf("note attribution: %+v", notes.attr)
	}
	if !strings.HasPrefix(notes.body, "# Standup") {
		t.Errorf("note body: %q", notes.body)
	}

	notes.dupNext = true
	out = call(t, reg, ctx, "capture_note", `{"title":"Standup","content":"We ship Friday.","visibility":"private"}`)
	if out["duplicate"] != true || notes.attr.Visibility != "private" {
		t.Errorf("duplicate/private note: %v %+v", out, notes.attr)
	}

	out = call(t, reg, ctx, "capture_url", `{"url":"https://example.com/a"}`)
	if out["duplicate"] != true || links.attr.CreatedBy != user.String() {
		t.Errorf("capture_url: %v %+v", out, links.attr)
	}

	if _, err := reg.ExecuteTool(ctx, "capture_note", json.RawMessage(`{"title":"x","content":"y","visibility":"public"}`)); err == nil {
		t.Error("invalid visibility accepted")
	}
	role = "viewer"
	if _, err := reg.ExecuteTool(ctx, "capture_note", json.RawMessage(`{"title":"x","content":"y"}`)); err == nil || !strings.Contains(err.Error(), "iewer") {
		t.Errorf("viewer capture: %v", err)
	}
	role = ""
	if _, err := reg.ExecuteTool(ctx, "capture_url", json.RawMessage(`{"url":"https://example.com"}`)); err == nil {
		t.Error("non-member capture accepted")
	}
}
