package client

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	apierrors "github.com/Brainers-Labs/breno/packages/sdk-go/errors"
	"github.com/Brainers-Labs/breno/packages/sdk-go/models"
)

const testToken = "sirmx_mcp_test"

// mock is a fake Breno API: each test registers handlers by "METHOD /path".
type mock struct {
	t        *testing.T
	routes   map[string]http.HandlerFunc
	lastReq  *http.Request
	lastBody []byte
}

func newMock(t *testing.T) (*mock, *Client) {
	m := &mock{t: t, routes: map[string]http.HandlerFunc{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+testToken {
			t.Errorf("Authorization = %q", got)
		}
		m.lastReq = r
		m.lastBody, _ = io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(m.lastBody))
		h, ok := m.routes[r.Method+" "+r.URL.Path]
		if !ok {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
			return
		}
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	return m, NewClient(Config{BaseURL: srv.URL, Token: testToken})
}

func ok(data any, meta any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": data, "meta": meta})
	}
}

var ctx = context.Background()

func TestBaseURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://x.test":         "https://x.test/api/v1",
		"https://x.test/":        "https://x.test/api/v1",
		"https://x.test/api/v1/": "https://x.test/api/v1",
	} {
		if got := NewClient(Config{BaseURL: in}).BaseURL(); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

func TestListDocumentsFiltersAndPaging(t *testing.T) {
	m, c := newMock(t)
	m.routes["GET /api/v1/documents"] = func(w http.ResponseWriter, r *http.Request) {
		off := r.URL.Query().Get("offset")
		if off == "" {
			ok([]map[string]any{{"id": "d1", "title": "One", "tags": []string{}, "owner": map[string]string{"id": "u", "name": "Ann"}, "source": map[string]any{"provider": "slack"}}},
				map[string]any{"limit": 1, "offset": 0, "count": 1, "has_more": true})(w, r)
			return
		}
		ok([]map[string]any{{"id": "d2", "title": "Two"}}, map[string]any{"limit": 1, "offset": 1, "count": 1, "has_more": false})(w, r)
	}
	since := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	p, err := c.ListDocuments(ctx, ListOptions{Limit: 1, SourceType: "note", Owner: "me", Query: "plan", UpdatedSince: since})
	if err != nil {
		t.Fatal(err)
	}
	q := m.lastReq.URL.Query()
	if q.Get("limit") != "1" || q.Get("source_type") != "note" || q.Get("owner") != "me" || q.Get("q") != "plan" || q.Get("updated_since") != "2026-01-02T03:04:05Z" {
		t.Errorf("query %v", q)
	}
	if len(p.Items) != 1 || p.Items[0].Owner.Name != "Ann" || p.Items[0].Source.Provider != "slack" || !p.HasMore() || p.Next().Offset != 1 {
		t.Errorf("page %+v", p)
	}

	var ids []string
	it := c.Documents(ListOptions{Limit: 1})
	for it.Next(ctx) {
		ids = append(ids, it.Document().ID)
	}
	if it.Err() != nil || strings.Join(ids, ",") != "d1,d2" {
		t.Errorf("iterator: %v %v", ids, it.Err())
	}
}

func TestListDocumentCards(t *testing.T) {
	m, c := newMock(t)
	m.routes["GET /api/v1/documents/cards"] = ok([]map[string]any{{"id": "c1", "summary": "S", "word_count": 12}}, map[string]any{"limit": 50})
	p, err := c.ListDocumentCards(ctx, ListOptions{Tag: "x"})
	if err != nil || p.Items[0].Summary != "S" || p.Items[0].WordCount != 12 || m.lastReq.URL.Query().Get("tag") != "x" {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestGetDocumentTextContent(t *testing.T) {
	m, c := newMock(t)
	m.routes["GET /api/v1/documents/d1"] = ok(map[string]any{"id": "d1", "title": "T", "sensitivity": "internal"}, nil)
	m.routes["GET /api/v1/documents/d1/text"] = ok(map[string]any{"document_id": "d1", "text": "hello"}, nil)
	m.routes["GET /api/v1/documents/d1/content"] = ok(map[string]any{"document_id": "d1", "plain_text": "p", "content_json": []int{1}}, nil)
	d, err := c.GetDocument(ctx, "d1")
	if err != nil || d.Title != "T" || d.Sensitivity != "internal" {
		t.Fatalf("%+v %v", d, err)
	}
	tx, err := c.GetText(ctx, "d1")
	if err != nil || tx.Text != "hello" {
		t.Fatalf("%+v %v", tx, err)
	}
	ct, err := c.GetContent(ctx, "d1")
	if err != nil || ct.PlainText != "p" || string(ct.ContentJSON) != "[1]" {
		t.Fatalf("%+v %v", ct, err)
	}
}

func TestUpdateNote(t *testing.T) {
	m, c := newMock(t)
	m.routes["PATCH /api/v1/documents/n1/content"] = ok(map[string]any{"id": "n1", "previous_version": 2}, nil)
	r, err := c.UpdateNote(ctx, "n1", models.ContentUpdate{PlainText: "new"})
	if err != nil || r.PreviousVersion != 2 || !strings.Contains(string(m.lastBody), `"plain_text":"new"`) {
		t.Fatalf("%+v %v %s", r, err, m.lastBody)
	}
}

func TestSearch(t *testing.T) {
	m, c := newMock(t)
	m.routes["POST /api/v1/search/query"] = ok([]map[string]any{{"document_id": "d1", "text": "x", "final_score": 0.9, "source": map[string]any{"provider": "notion", "url": "https://n"}}}, nil)
	res, err := c.Search(ctx, "zebra", "")
	if err != nil || len(res) != 1 || res[0].Source.URL != "https://n" || string(m.lastBody) != `{"query":"zebra"}` {
		t.Fatalf("%+v %v %s", res, err, m.lastBody)
	}
}

func TestAsk(t *testing.T) {
	m, c := newMock(t)
	m.routes["POST /api/v1/search/ask"] = ok(map[string]any{"answer": "42", "evidence": []map[string]any{{"document_id": "d1"}}}, nil)
	a, err := c.Ask(ctx, models.AskRequest{Question: "q?", Sources: "knowledge"})
	if err != nil || a.Answer != "42" || a.Evidence[0].DocumentID != "d1" {
		t.Fatalf("%+v %v", a, err)
	}
}

func TestAskStream(t *testing.T) {
	m, c := newMock(t)
	m.routes["GET /api/v1/search/ask/stream"] = func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("question") != "q?" {
			t.Errorf("question %q", r.URL.Query().Get("question"))
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "event: chunk\ndata: {\"text\":\"Hel\"}\n\nevent: chunk\ndata: {\"text\":\"lo\"}\n\nevent: done\ndata: {\"answer\":\"Hello\",\"evidence\":[]}\n\n")
	}
	s, err := c.AskStream(ctx, models.AskRequest{Question: "q?"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var text string
	var final *models.Answer
	for s.Next() {
		ev := s.Event()
		if ev.Type == "chunk" {
			text += ev.Text
		} else {
			final = ev.Answer
		}
	}
	if s.Err() != nil || text != "Hello" || final == nil || final.Answer != "Hello" {
		t.Fatalf("%q %+v %v", text, final, s.Err())
	}
}

func TestAskStreamError(t *testing.T) {
	m, c := newMock(t)
	m.routes["GET /api/v1/search/ask/stream"] = func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "event: error\ndata: {\"message\":\"model down\"}\n\n")
	}
	s, err := c.AskStream(ctx, models.AskRequest{Question: "q"})
	if err != nil {
		t.Fatal(err)
	}
	for s.Next() {
	}
	if s.Err() == nil || !strings.Contains(s.Err().Error(), "model down") {
		t.Fatalf("err %v", s.Err())
	}
}

func TestExport(t *testing.T) {
	m, c := newMock(t)
	m.routes["POST /api/v1/knowledge/export"] = ok(map[string]any{"bundle_version": "1", "documents": []map[string]any{{"title": "A", "content": "x"}}}, nil)
	b, err := c.Export(ctx, "d1")
	if err != nil || b.Documents[0].Title != "A" || string(m.lastBody) != `{"doc_ids":["d1"]}` {
		t.Fatalf("%+v %v %s", b, err, m.lastBody)
	}
	m.routes["POST /api/v1/knowledge/export/zip"] = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write([]byte("PK\x03\x04zip"))
	}
	var buf bytes.Buffer
	n, err := c.ExportZip(ctx, &buf)
	if err != nil || n != 7 || !bytes.HasPrefix(buf.Bytes(), []byte("PK")) {
		t.Fatalf("%d %v", n, err)
	}
}

func TestUploadAndCaptureNote(t *testing.T) {
	m, c := newMock(t)
	m.routes["POST /api/v1/documents/upload"] = func(w http.ResponseWriter, r *http.Request) {
		f, h, err := r.FormFile("file")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(f)
		w.WriteHeader(201)
		ok(map[string]any{"id": "u1", "status": "queued", "duplicate": false,
			"metadata": map[string]any{"filename": h.Filename, "size": len(b)}}, nil)(w, r)
		if r.FormValue("source_type") != "" && h.Filename != "Plan.md" {
			t.Errorf("note filename %q", h.Filename)
		}
	}
	u, err := c.UploadFile(ctx, "a.pdf", strings.NewReader("%PDF"), UploadOptions{Visibility: "private"})
	if err != nil || u.ID != "u1" || u.Metadata.Filename != "a.pdf" || m.lastReq.FormValue("visibility") != "private" {
		t.Fatalf("%+v %v", u, err)
	}
	n, err := c.CaptureNote(ctx, "Plan", "# Plan", "")
	if err != nil || n.Metadata.Filename != "Plan.md" || m.lastReq.FormValue("source_type") != "note" {
		t.Fatalf("%+v %v", n, err)
	}
}

func TestCaptureURL(t *testing.T) {
	m, c := newMock(t)
	m.routes["POST /api/v1/documents/capture"] = func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(202)
		ok(map[string]any{"document_id": "c1", "status": "queued", "duplicate": true}, nil)(w, r)
	}
	r, err := c.CaptureURL(ctx, models.CaptureRequest{URL: "https://e.test"})
	if err != nil || r.DocumentID != "c1" || !r.Duplicate || !strings.Contains(string(m.lastBody), "https://e.test") {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestListSources(t *testing.T) {
	m, c := newMock(t)
	m.routes["GET /api/v1/connectors"] = ok([]map[string]any{{"id": "n1", "provider_name": "github", "state": "connected"}}, nil)
	m.routes["GET /api/v1/integrations/connections"] = ok(map[string]any{"connections": []map[string]any{{"id": "h1", "provider": "notion", "sync": map[string]any{"syncable": true, "last": map[string]any{"state": "completed"}}}}}, nil)
	s, err := c.ListSources(ctx)
	if err != nil || s.Connectors[0].ProviderName != "github" || s.Connections[0].Sync.Last.State != "completed" {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestTypedErrors(t *testing.T) {
	m, c := newMock(t)
	m.routes["POST /api/v1/knowledge/export"] = func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(403)
		_, _ = io.WriteString(w, `{"success":false,"error":{"code":"INSUFFICIENT_SCOPE","message":"This token lacks the 'export' scope","details":{"required_scope":"export"}}}`)
	}
	m.routes["GET /api/v1/documents"] = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(429)
		_, _ = io.WriteString(w, `{"success":false,"error":{"code":"RATE_LIMIT_EXCEEDED","message":"slow down"}}`)
	}
	m.routes["GET /api/v1/documents/x"] = func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
		_, _ = io.WriteString(w, `not json`)
	}
	_, err := c.Export(ctx)
	if !apierrors.IsForbidden(err) || !apierrors.IsInsufficientScope(err) {
		t.Errorf("export err %v", err)
	}
	_, err = c.ListDocuments(ctx, ListOptions{})
	if e, ok := apierrors.As(err); !ok || !apierrors.IsRateLimited(err) || e.RetryAfter != time.Minute {
		t.Errorf("rate err %v", err)
	}
	_, err = c.GetDocument(ctx, "x")
	if !apierrors.IsNotFound(err) {
		t.Errorf("404 err %v", err)
	}
}
