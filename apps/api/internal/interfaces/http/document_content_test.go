package http

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/metering"
	"github.com/google/uuid"
)

func strPtr(s string) *string { return &s }

func TestContentEditable(t *testing.T) {
	cases := []struct {
		name string
		doc  *entities.Document
		want bool
	}{
		{"markdown note", &entities.Document{StoragePath: "2026/07/21/abc.md"}, true},
		{"markdown extension uppercase", &entities.Document{StoragePath: "2026/07/21/abc.MD"}, true},
		{"txt upload", &entities.Document{StoragePath: "2026/07/21/abc.txt"}, true},
		{"markdown extension long form", &entities.Document{StoragePath: "2026/07/21/abc.markdown"}, true},
		{"pdf upload", &entities.Document{StoragePath: "2026/07/21/abc.pdf"}, false},
		{"docx upload", &entities.Document{StoragePath: "2026/07/21/abc.docx"}, false},
		{"markdown-looking but a URL capture", &entities.Document{StoragePath: "2026/07/21/abc.md", SourceURL: strPtr("https://example.com/page")}, false},
		{"no extension", &entities.Document{StoragePath: "2026/07/21/abc"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := contentEditable(c.doc); got != c.want {
				t.Errorf("contentEditable(%+v) = %v, want %v", c.doc, got, c.want)
			}
		})
	}
}

type fakeEvidenceRepoForContent struct {
	plainText   string
	contentJSON *string
	found       bool
	saved       struct {
		docID, plainText, contentJSON string
	}
}

func (f *fakeEvidenceRepoForContent) Create(context.Context, *entities.Evidence) error { return nil }
func (f *fakeEvidenceRepoForContent) GetByID(context.Context, string) (*entities.Evidence, error) {
	return nil, errNotFound
}
func (f *fakeEvidenceRepoForContent) ListByDocument(context.Context, string) ([]*entities.Evidence, error) {
	return nil, nil
}
func (f *fakeEvidenceRepoForContent) Delete(context.Context, string) error { return nil }
func (f *fakeEvidenceRepoForContent) GetContentByDocument(_ context.Context, docID string) (string, *string, error) {
	if !f.found {
		return "", nil, errNotFound
	}
	return f.plainText, f.contentJSON, nil
}
func (f *fakeEvidenceRepoForContent) UpdateContent(_ context.Context, docID, plainText, contentJSON string) error {
	f.saved.docID, f.saved.plainText, f.saved.contentJSON = docID, plainText, contentJSON
	return nil
}
func (f *fakeEvidenceRepoForContent) WordCountsForDocs(context.Context, []string) (map[string]int, error) {
	return map[string]int{}, nil
}

func TestDocumentHandler_GetContent_RejectsNonEditableDocument(t *testing.T) {
	orgID := uuid.New()
	h := newTestDocumentHandler(map[string]*entities.Document{
		"doc-1": {ID: "doc-1", OrgID: orgID.String(), StoragePath: "2026/07/21/abc.pdf"},
	})
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/documents/doc-1/content", nil), "id", "doc-1"), orgID)
	rec := httptest.NewRecorder()

	h.GetContent(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for a non-editable document, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDocumentHandler_GetContent_CrossTenantIs404(t *testing.T) {
	victimOrg := uuid.New().String()
	attackerOrg := uuid.New()
	h := newTestDocumentHandler(map[string]*entities.Document{
		"doc-1": {ID: "doc-1", OrgID: victimOrg, StoragePath: "2026/07/21/abc.md"},
	})
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/documents/doc-1/content", nil), "id", "doc-1"), attackerOrg)
	rec := httptest.NewRecorder()

	h.GetContent(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 for another org's document, got %d", rec.Code)
	}
}

func TestDocumentHandler_GetContent_ReturnsSavedBlocks(t *testing.T) {
	orgID := uuid.New()
	h := newTestDocumentHandler(map[string]*entities.Document{
		"doc-1": {ID: "doc-1", OrgID: orgID.String(), StoragePath: "2026/07/21/abc.md"},
	})
	h.SetEvidenceRepo(&fakeEvidenceRepoForContent{
		found: true, plainText: "hello world", contentJSON: strPtr(`[{"type":"paragraph"}]`),
	})
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/documents/doc-1/content", nil), "id", "doc-1"), orgID)
	rec := httptest.NewRecorder()

	h.GetContent(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("hello world")) {
		t.Errorf("expected plain_text in response, got %s", rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`"paragraph"`)) {
		t.Errorf("expected content_json in response, got %s", rec.Body.String())
	}
}

// fakeJobRepoForContent records created jobs by docID — unlike
// fakeJobRepoForProcessing (processing_handler_test.go), whose Create() is a
// deliberate no-op for its own tests' purposes.
type fakeJobRepoForContent struct {
	byDoc map[string]*entities.ProcessingJob
}

func (f *fakeJobRepoForContent) Create(_ context.Context, job *entities.ProcessingJob) error {
	f.byDoc[job.DocID] = job
	return nil
}
func (f *fakeJobRepoForContent) GetByDocumentID(_ context.Context, docID string) (*entities.ProcessingJob, error) {
	if j, ok := f.byDoc[docID]; ok {
		return j, nil
	}
	return nil, errNotFound
}
func (f *fakeJobRepoForContent) GetByJobID(context.Context, string) (*entities.ProcessingJob, error) {
	return nil, errNotFound
}
func (f *fakeJobRepoForContent) UpdateStatus(context.Context, string, string, string) error {
	return nil
}
func (f *fakeJobRepoForContent) ListQueued(context.Context, int) ([]*entities.ProcessingJob, error) {
	return nil, nil
}

func TestDocumentHandler_UpdateContent_RejectsNonEditableDocument(t *testing.T) {
	orgID := uuid.New()
	h := newTestDocumentHandler(map[string]*entities.Document{
		"doc-1": {ID: "doc-1", OrgID: orgID.String(), StoragePath: "2026/07/21/abc.pdf"},
	})
	body := bytes.NewBufferString(`{"plain_text":"hi","content_json":[{"type":"paragraph"}]}`)
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodPatch, "/api/v1/documents/doc-1/content", body), "id", "doc-1"), orgID)
	rec := httptest.NewRecorder()

	h.UpdateContent(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for a non-editable document, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDocumentHandler_UpdateContent_SavesAndQueuesReprocessing(t *testing.T) {
	orgID := uuid.New()
	jobRepo := &fakeJobRepoForContent{byDoc: map[string]*entities.ProcessingJob{}}
	h := NewDocumentHandler(
		nil,
		&fakeDocRepoForProcessing{docs: map[string]*entities.Document{
			"doc-1": {ID: "doc-1", OrgID: orgID.String(), StoragePath: "2026/07/21/abc.md"},
		}},
		jobRepo,
		metering.NewService(nil),
		slog.Default(),
	)
	evRepo := &fakeEvidenceRepoForContent{}
	h.SetEvidenceRepo(evRepo)

	body := bytes.NewBufferString(`{"plain_text":"hello world","content_json":[{"type":"paragraph"}]}`)
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodPatch, "/api/v1/documents/doc-1/content", body), "id", "doc-1"), orgID)
	rec := httptest.NewRecorder()

	h.UpdateContent(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if evRepo.saved.plainText != "hello world" {
		t.Errorf("expected saved plain text, got %q", evRepo.saved.plainText)
	}
	if evRepo.saved.contentJSON != `[{"type":"paragraph"}]` {
		t.Errorf("expected saved content_json, got %q", evRepo.saved.contentJSON)
	}
	if _, err := jobRepo.GetByDocumentID(context.Background(), "doc-1"); err != nil {
		t.Errorf("expected a reprocessing job to be queued, got error: %v", err)
	}
}

func TestDocumentHandler_UpdateContent_SkipsReprocessingWhenTextIsBlank(t *testing.T) {
	orgID := uuid.New()
	jobRepo := &fakeJobRepoForContent{byDoc: map[string]*entities.ProcessingJob{}}
	h := NewDocumentHandler(
		nil,
		&fakeDocRepoForProcessing{docs: map[string]*entities.Document{
			"doc-1": {ID: "doc-1", OrgID: orgID.String(), StoragePath: "2026/07/21/abc.md"},
		}},
		jobRepo,
		metering.NewService(nil),
		slog.Default(),
	)
	h.SetEvidenceRepo(&fakeEvidenceRepoForContent{})

	body := bytes.NewBufferString(`{"plain_text":"   ","content_json":[]}`)
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodPatch, "/api/v1/documents/doc-1/content", body), "id", "doc-1"), orgID)
	rec := httptest.NewRecorder()

	h.UpdateContent(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := jobRepo.GetByDocumentID(context.Background(), "doc-1"); err == nil {
		t.Errorf("expected no reprocessing job for blank content")
	}
}
