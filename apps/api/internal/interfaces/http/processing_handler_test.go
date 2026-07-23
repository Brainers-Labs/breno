package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/domain/entities"
	"github.com/google/uuid"
)

// --- minimal in-memory fakes, just enough to exercise the org-scoping fix ---

type fakeDocRepoForProcessing struct {
	docs map[string]*entities.Document // id -> doc (with OrgID set)
}

func (f *fakeDocRepoForProcessing) Create(context.Context, *entities.Document) error { return nil }
func (f *fakeDocRepoForProcessing) GetByID(_ context.Context, id string) (*entities.Document, error) {
	if d, ok := f.docs[id]; ok {
		return d, nil
	}
	return nil, errNotFound
}
func (f *fakeDocRepoForProcessing) GetByIDForOrg(_ context.Context, id, orgID string) (*entities.Document, error) {
	d, ok := f.docs[id]
	if !ok || d.OrgID != orgID {
		return nil, errNotFound
	}
	return d, nil
}
func (f *fakeDocRepoForProcessing) GetByHash(context.Context, string) (*entities.Document, error) {
	return nil, errNotFound
}
func (f *fakeDocRepoForProcessing) GetBySourceURL(context.Context, string, string) (*entities.Document, error) {
	return nil, nil
}
func (f *fakeDocRepoForProcessing) ListByOrg(context.Context, string) ([]*entities.Document, error) {
	return nil, nil
}
func (f *fakeDocRepoForProcessing) ListByOrgPage(context.Context, string, int, int) ([]*entities.Document, error) {
	return nil, nil
}
func (f *fakeDocRepoForProcessing) ListByOrgPaginated(context.Context, string, string, int) ([]*entities.Document, string, error) {
	return nil, "", nil
}
func (f *fakeDocRepoForProcessing) Update(context.Context, *entities.Document) error { return nil }
func (f *fakeDocRepoForProcessing) UpdateTags(context.Context, string, string, []string) error {
	return nil
}
func (f *fakeDocRepoForProcessing) Delete(_ context.Context, id string) error {
	delete(f.docs, id)
	return nil
}
func (f *fakeDocRepoForProcessing) CreateShare(context.Context, string) (string, error) {
	return "", nil
}
func (f *fakeDocRepoForProcessing) GetByShareToken(context.Context, string) (*entities.Document, error) {
	return nil, nil
}
func (f *fakeDocRepoForProcessing) CreateLink(context.Context, string, string, string, string) error {
	return nil
}
func (f *fakeDocRepoForProcessing) DeleteLink(context.Context, string, string, string) error {
	return nil
}
func (f *fakeDocRepoForProcessing) LinkedDocumentIDs(context.Context, string, string) ([]string, error) {
	return nil, nil
}

type fakeJobRepoForProcessing struct {
	byDoc map[string]*entities.ProcessingJob // docID -> job
	byID  map[string]*entities.ProcessingJob // jobID -> job
}

func (f *fakeJobRepoForProcessing) Create(context.Context, *entities.ProcessingJob) error { return nil }
func (f *fakeJobRepoForProcessing) GetByDocumentID(_ context.Context, docID string) (*entities.ProcessingJob, error) {
	if j, ok := f.byDoc[docID]; ok {
		return j, nil
	}
	return nil, errNotFound
}
func (f *fakeJobRepoForProcessing) GetByJobID(_ context.Context, jobID string) (*entities.ProcessingJob, error) {
	if j, ok := f.byID[jobID]; ok {
		return j, nil
	}
	return nil, errNotFound
}
func (f *fakeJobRepoForProcessing) UpdateStatus(context.Context, string, string, string) error {
	return nil
}
func (f *fakeJobRepoForProcessing) ListQueued(context.Context, int) ([]*entities.ProcessingJob, error) {
	return nil, nil
}

type fakeAnalysisRepoForProcessing struct {
	byDoc map[string]*entities.AIAnalysisResult
}

func (f *fakeAnalysisRepoForProcessing) Upsert(context.Context, *entities.AIAnalysisResult) error {
	return nil
}
func (f *fakeAnalysisRepoForProcessing) GetByDocument(_ context.Context, docID string) (*entities.AIAnalysisResult, error) {
	if a, ok := f.byDoc[docID]; ok {
		return a, nil
	}
	return nil, errNotFound
}
func (f *fakeAnalysisRepoForProcessing) SummariesForDocs(context.Context, []string) (map[string]string, error) {
	return nil, nil
}

var errNotFound = &notFoundErr{}

type notFoundErr struct{}

func (*notFoundErr) Error() string { return "not found" }

type fakeEntityRepoForProcessing struct{}

func (fakeEntityRepoForProcessing) Create(context.Context, *entities.AIEntity) error { return nil }
func (fakeEntityRepoForProcessing) ListByDocument(context.Context, string) ([]*entities.AIEntity, error) {
	return nil, nil
}
func (fakeEntityRepoForProcessing) ListByJob(context.Context, string) ([]*entities.AIEntity, error) {
	return nil, nil
}
func (fakeEntityRepoForProcessing) DeleteByDocument(context.Context, string) error { return nil }
func (fakeEntityRepoForProcessing) CountsForDocs(context.Context, []string) (map[string]int, error) {
	return map[string]int{}, nil
}

type fakeRelationRepoForProcessing struct{}

func (fakeRelationRepoForProcessing) Create(context.Context, *entities.AIRelationship) error {
	return nil
}
func (fakeRelationRepoForProcessing) ListByDocument(context.Context, string) ([]*entities.AIRelationship, error) {
	return nil, nil
}
func (fakeRelationRepoForProcessing) ListValidAt(context.Context, string, time.Time, int) ([]*entities.AIRelationship, error) {
	return nil, nil
}
func (fakeRelationRepoForProcessing) DeleteByDocument(context.Context, string) error { return nil }

// --- tests ---

// The core regression this locks in: before this fix, none of these three
// endpoints checked tenant identity at all, and the repositories they call
// aren't org-scoped by themselves — so any authenticated user of ANY org
// could read another org's document analysis/job status, or trigger
// reprocessing of another org's document, just by guessing a UUID.

func TestProcessingHandler_GetDocumentAnalysis_RequiresIdentity(t *testing.T) {
	h := NewProcessingHandler(nil, &fakeDocRepoForProcessing{docs: map[string]*entities.Document{}}, &fakeJobRepoForProcessing{}, nil, nil, &fakeAnalysisRepoForProcessing{}, nil)
	req := withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/documents/x/analysis", nil), "id", "doc-1")
	rec := httptest.NewRecorder()

	h.GetDocumentAnalysis(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestProcessingHandler_GetDocumentAnalysis_CrossTenantIs404NotLeak(t *testing.T) {
	victimOrg := uuid.New().String()
	attackerOrg := uuid.New()
	docRepo := &fakeDocRepoForProcessing{docs: map[string]*entities.Document{
		"doc-1": {ID: "doc-1", OrgID: victimOrg},
	}}
	analysisRepo := &fakeAnalysisRepoForProcessing{byDoc: map[string]*entities.AIAnalysisResult{
		"doc-1": {DocID: "doc-1", Summary: "victim org's private summary"},
	}}
	h := NewProcessingHandler(nil, docRepo, &fakeJobRepoForProcessing{}, nil, nil, analysisRepo, nil)

	req := withIdentity(
		withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/documents/doc-1/analysis", nil), "id", "doc-1"),
		attackerOrg,
	)
	rec := httptest.NewRecorder()

	h.GetDocumentAnalysis(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for a document belonging to another org, got %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "victim org's private summary") {
		t.Error("cross-tenant analysis content leaked into the response")
	}
}

func TestProcessingHandler_GetDocumentAnalysis_SameOrgSucceeds(t *testing.T) {
	orgID := uuid.New().String()
	docRepo := &fakeDocRepoForProcessing{docs: map[string]*entities.Document{
		"doc-1": {ID: "doc-1", OrgID: orgID},
	}}
	analysisRepo := &fakeAnalysisRepoForProcessing{byDoc: map[string]*entities.AIAnalysisResult{
		"doc-1": {DocID: "doc-1", Summary: "my own summary"},
	}}
	h := NewProcessingHandler(nil, docRepo, &fakeJobRepoForProcessing{}, fakeEntityRepoForProcessing{}, fakeRelationRepoForProcessing{}, analysisRepo, nil)

	orgUUID, _ := uuid.Parse(orgID)
	req := withIdentity(
		withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/documents/doc-1/analysis", nil), "id", "doc-1"),
		orgUUID,
	)
	rec := httptest.NewRecorder()

	h.GetDocumentAnalysis(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for the document's own org, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestProcessingHandler_GetProcessingStatus_CrossTenantIs404(t *testing.T) {
	victimOrg := uuid.New().String()
	attackerOrg := uuid.New()
	jobRepo := &fakeJobRepoForProcessing{byID: map[string]*entities.ProcessingJob{
		"job-1": {ID: "job-1", DocID: "doc-1", OrgID: victimOrg, Status: "completed"},
	}}
	h := NewProcessingHandler(nil, &fakeDocRepoForProcessing{docs: map[string]*entities.Document{}}, jobRepo, nil, nil, &fakeAnalysisRepoForProcessing{}, nil)

	req := withIdentity(
		withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/processing/status/job-1", nil), "jobId", "job-1"),
		attackerOrg,
	)
	rec := httptest.NewRecorder()

	h.GetProcessingStatus(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 for a job belonging to another org, got %d", rec.Code)
	}
}

func TestProcessingHandler_TriggerProcessing_CrossTenantIs404(t *testing.T) {
	victimOrg := uuid.New().String()
	attackerOrg := uuid.New()
	jobRepo := &fakeJobRepoForProcessing{byDoc: map[string]*entities.ProcessingJob{
		"doc-1": {ID: "job-1", DocID: "doc-1", OrgID: victimOrg, Status: "queued"},
	}}
	h := NewProcessingHandler(nil, &fakeDocRepoForProcessing{docs: map[string]*entities.Document{}}, jobRepo, nil, nil, &fakeAnalysisRepoForProcessing{}, nil)

	req := withIdentity(
		withURLParam(httptest.NewRequest(http.MethodPost, "/api/v1/processing/run/doc-1", nil), "documentId", "doc-1"),
		attackerOrg,
	)
	rec := httptest.NewRecorder()

	h.TriggerProcessing(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 (and no reprocessing triggered) for another org's document, got %d", rec.Code)
	}
}

func TestBulkAction_RequiresIdentity(t *testing.T) {
	h := NewProcessingHandler(nil, &fakeDocRepoForProcessing{docs: map[string]*entities.Document{}}, &fakeJobRepoForProcessing{}, nil, nil, &fakeAnalysisRepoForProcessing{}, nil)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents/bulk-action", strings.NewReader(`{"ids":["doc-1"],"action":"tag"}`))
	rec := httptest.NewRecorder()
	h.BulkAction(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401 without an authenticated identity", rec.Code)
	}
}

func TestBulkAction_RejectsInvalidAction(t *testing.T) {
	h := NewProcessingHandler(nil, &fakeDocRepoForProcessing{docs: map[string]*entities.Document{}}, &fakeJobRepoForProcessing{}, nil, nil, &fakeAnalysisRepoForProcessing{}, nil)

	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/documents/bulk-action", strings.NewReader(`{"ids":["doc-1"],"action":"delete"}`)), uuid.New())
	rec := httptest.NewRecorder()
	h.BulkAction(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 for an action outside summarize/tag/connect", rec.Code)
	}
}

func TestBulkAction_RejectsEmptyIDs(t *testing.T) {
	h := NewProcessingHandler(nil, &fakeDocRepoForProcessing{docs: map[string]*entities.Document{}}, &fakeJobRepoForProcessing{}, nil, nil, &fakeAnalysisRepoForProcessing{}, nil)

	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/documents/bulk-action", strings.NewReader(`{"ids":[],"action":"tag"}`)), uuid.New())
	rec := httptest.NewRecorder()
	h.BulkAction(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 for an empty ids list", rec.Code)
	}
}

func TestBulkAction_RejectsOverTheCap(t *testing.T) {
	h := NewProcessingHandler(nil, &fakeDocRepoForProcessing{docs: map[string]*entities.Document{}}, &fakeJobRepoForProcessing{}, nil, nil, &fakeAnalysisRepoForProcessing{}, nil)

	ids := make([]string, MaxBulkActionItems+1)
	for i := range ids {
		ids[i] = uuid.New().String()
	}
	body, _ := json.Marshal(map[string]interface{}{"ids": ids, "action": "tag"})
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/documents/bulk-action", bytes.NewReader(body)), uuid.New())
	rec := httptest.NewRecorder()
	h.BulkAction(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 for a batch over %d", rec.Code, MaxBulkActionItems)
	}
}

func TestBulkAction_TagRejectsUnknownDocumentPerItem(t *testing.T) {
	h := NewProcessingHandler(nil, &fakeDocRepoForProcessing{docs: map[string]*entities.Document{}}, &fakeJobRepoForProcessing{}, nil, nil, &fakeAnalysisRepoForProcessing{}, nil)

	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/documents/bulk-action", strings.NewReader(`{"ids":["missing-doc"],"action":"tag"}`)), uuid.New())
	rec := httptest.NewRecorder()
	h.BulkAction(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (per-item rejection, not a request-level failure)", rec.Code)
	}
	var envelope struct {
		Data []BulkActionResult `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &envelope)
	if len(envelope.Data) != 1 || envelope.Data[0].Status != "rejected" {
		t.Errorf("results = %+v, want exactly one rejected item for an unknown document", envelope.Data)
	}
}

func TestBulkAction_SummarizeRejectsDocumentWithNoJob(t *testing.T) {
	h := NewProcessingHandler(nil, &fakeDocRepoForProcessing{docs: map[string]*entities.Document{}}, &fakeJobRepoForProcessing{}, nil, nil, &fakeAnalysisRepoForProcessing{}, nil)

	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/documents/bulk-action", strings.NewReader(`{"ids":["missing-doc"],"action":"summarize"}`)), uuid.New())
	rec := httptest.NewRecorder()
	h.BulkAction(rec, req)

	var envelope struct {
		Data []BulkActionResult `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &envelope)
	if len(envelope.Data) != 1 || envelope.Data[0].Status != "rejected" {
		t.Errorf("results = %+v, want exactly one rejected item when no processing job exists", envelope.Data)
	}
}
