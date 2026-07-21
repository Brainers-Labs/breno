package http

import (
	"bytes"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/metering"
	"github.com/google/uuid"
)

// newTestDocumentHandler reuses the fakeDocRepoForProcessing /
// fakeJobRepoForProcessing fakes already defined in processing_handler_test.go
// (same package) — both handlers depend on the same repository interfaces.
func newTestDocumentHandler(docs map[string]*entities.Document) *DocumentHandler {
	return NewDocumentHandler(
		nil,
		&fakeDocRepoForProcessing{docs: docs},
		&fakeJobRepoForProcessing{byDoc: map[string]*entities.ProcessingJob{}, byID: map[string]*entities.ProcessingJob{}},
		metering.NewService(nil),
		slog.Default(),
	)
}

func TestDocumentHandler_Upload_MissingFile(t *testing.T) {
	h := newTestDocumentHandler(nil)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()

	h.Upload(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a multipart request missing the 'file' field, got %d", rec.Code)
	}
}

func TestDocumentHandler_Upload_RequiresIdentity(t *testing.T) {
	h := newTestDocumentHandler(nil)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "note.txt")
	fw.Write([]byte("hello"))
	mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()

	h.Upload(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity (past file validation), got %d", rec.Code)
	}
}

func TestDocumentHandler_GetDocument_RequiresIdentity(t *testing.T) {
	h := newTestDocumentHandler(nil)
	req := withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/documents/x", nil), "id", "doc-1")
	rec := httptest.NewRecorder()

	h.GetDocument(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestDocumentHandler_GetDocument_CrossTenantIs404(t *testing.T) {
	victimOrg := uuid.New().String()
	attackerOrg := uuid.New()
	h := newTestDocumentHandler(map[string]*entities.Document{
		"doc-1": {ID: "doc-1", OrgID: victimOrg, Title: "victim's private doc"},
	})
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/documents/doc-1", nil), "id", "doc-1"), attackerOrg)
	rec := httptest.NewRecorder()

	h.GetDocument(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 for another org's document, got %d", rec.Code)
	}
}

func TestDocumentHandler_GetDocument_SameOrgSucceeds(t *testing.T) {
	orgID := uuid.New()
	h := newTestDocumentHandler(map[string]*entities.Document{
		"doc-1": {ID: "doc-1", OrgID: orgID.String(), Title: "my doc"},
	})
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/documents/doc-1", nil), "id", "doc-1"), orgID)
	rec := httptest.NewRecorder()

	h.GetDocument(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for the document's own org, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDocumentHandler_GetText_RequiresIdentity(t *testing.T) {
	h := newTestDocumentHandler(nil)
	req := withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/documents/x/text", nil), "id", "doc-1")
	rec := httptest.NewRecorder()

	h.GetText(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestDocumentHandler_GetText_CrossTenantIs404(t *testing.T) {
	victimOrg := uuid.New().String()
	attackerOrg := uuid.New()
	h := newTestDocumentHandler(map[string]*entities.Document{
		"doc-1": {ID: "doc-1", OrgID: victimOrg},
	})
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/documents/doc-1/text", nil), "id", "doc-1"), attackerOrg)
	rec := httptest.NewRecorder()

	h.GetText(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 for another org's document, got %d", rec.Code)
	}
}

func TestDocumentHandler_UpdateTags_InvalidJSONBody(t *testing.T) {
	h := newTestDocumentHandler(map[string]*entities.Document{})
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodPatch, "/api/v1/documents/x/tags", bytes.NewBufferString("{not json")), "id", "doc-1"), uuid.New())
	rec := httptest.NewRecorder()

	h.UpdateTags(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestDocumentHandler_UpdateTags_RequiresIdentity(t *testing.T) {
	h := newTestDocumentHandler(nil)
	req := withURLParam(httptest.NewRequest(http.MethodPatch, "/api/v1/documents/x/tags", bytes.NewBufferString(`{}`)), "id", "doc-1")
	rec := httptest.NewRecorder()

	h.UpdateTags(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestDocumentHandler_ListCards_RequiresIdentity(t *testing.T) {
	h := newTestDocumentHandler(nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/documents/cards", nil)
	rec := httptest.NewRecorder()

	h.ListCards(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestDocumentHandler_ListDocuments_RequiresIdentity(t *testing.T) {
	h := newTestDocumentHandler(nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/documents", nil)
	rec := httptest.NewRecorder()

	h.ListDocuments(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestDocumentHandler_DeleteDocument_CrossTenantIs404NotDeleted(t *testing.T) {
	victimOrg := uuid.New().String()
	attackerOrg := uuid.New()
	docRepo := &fakeDocRepoForProcessing{docs: map[string]*entities.Document{
		"doc-1": {ID: "doc-1", OrgID: victimOrg},
	}}
	h := NewDocumentHandler(nil, docRepo, &fakeJobRepoForProcessing{}, metering.NewService(nil), slog.Default())

	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodDelete, "/api/v1/documents/doc-1", nil), "id", "doc-1"), attackerOrg)
	rec := httptest.NewRecorder()

	h.DeleteDocument(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 for another org's document, got %d", rec.Code)
	}
	if _, stillExists := docRepo.docs["doc-1"]; !stillExists {
		t.Error("the victim org's document must not have been deleted by a cross-tenant request")
	}
}

func TestDocumentHandler_GetDocumentStatus_CrossTenantIs404(t *testing.T) {
	victimOrg := uuid.New().String()
	attackerOrg := uuid.New()
	h := newTestDocumentHandler(map[string]*entities.Document{
		"doc-1": {ID: "doc-1", OrgID: victimOrg},
	})
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/documents/doc-1/status", nil), "id", "doc-1"), attackerOrg)
	rec := httptest.NewRecorder()

	h.GetDocumentStatus(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 for another org's document, got %d", rec.Code)
	}
}
