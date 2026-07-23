package services

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"company-brain/api/internal/ai/providers"
	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/metering"
)

type mockDocRepo struct {
	docs []*entities.Document
}

func (m *mockDocRepo) Create(ctx context.Context, doc *entities.Document) error {
	m.docs = append(m.docs, doc)
	return nil
}
func (m *mockDocRepo) GetByID(ctx context.Context, id string) (*entities.Document, error) {
	for _, d := range m.docs {
		if d.ID == id {
			return d, nil
		}
	}
	return nil, nil
}
func (m *mockDocRepo) GetByIDForOrg(ctx context.Context, id string, orgID string) (*entities.Document, error) {
	return m.GetByID(ctx, id)
}
func (m *mockDocRepo) GetByHash(ctx context.Context, hash string) (*entities.Document, error) {
	return nil, nil
}
func (m *mockDocRepo) GetBySourceURL(ctx context.Context, sourceURL string, orgID string) (*entities.Document, error) {
	for _, d := range m.docs {
		if d.OrgID == orgID && d.SourceURL != nil && *d.SourceURL == sourceURL {
			return d, nil
		}
	}
	return nil, nil
}
func (m *mockDocRepo) ListByOrg(ctx context.Context, orgID string) ([]*entities.Document, error) {
	return m.docs, nil
}
func (m *mockDocRepo) ListByOrgPage(ctx context.Context, orgID string, limit, offset int) ([]*entities.Document, error) {
	return m.docs, nil
}
func (m *mockDocRepo) ListByOrgPaginated(ctx context.Context, orgID string, cursor string, limit int) ([]*entities.Document, string, error) {
	return m.docs, "", nil
}
func (m *mockDocRepo) Update(ctx context.Context, doc *entities.Document) error {
	return nil
}
func (m *mockDocRepo) UpdateTags(ctx context.Context, id string, orgID string, tags []string) error {
	return nil
}
func (m *mockDocRepo) Delete(ctx context.Context, id string) error {
	return nil
}
func (m *mockDocRepo) CreateShare(ctx context.Context, docID string) (string, error) {
	return "", nil
}
func (m *mockDocRepo) GetByShareToken(ctx context.Context, token string) (*entities.Document, error) {
	return nil, nil
}
func (m *mockDocRepo) CreateLink(ctx context.Context, orgID, createdBy, idA, idB string) error {
	return nil
}
func (m *mockDocRepo) DeleteLink(ctx context.Context, orgID, idA, idB string) error {
	return nil
}
func (m *mockDocRepo) LinkedDocumentIDs(ctx context.Context, orgID, docID string) ([]string, error) {
	return nil, nil
}

type mockEvRepo struct{}

func (m *mockEvRepo) Create(ctx context.Context, ev *entities.Evidence) error { return nil }
func (m *mockEvRepo) GetByID(ctx context.Context, id string) (*entities.Evidence, error) {
	return nil, nil
}
func (m *mockEvRepo) ListByDocument(ctx context.Context, docID string) ([]*entities.Evidence, error) {
	return nil, nil
}
func (m *mockEvRepo) Delete(ctx context.Context, id string) error { return nil }
func (m *mockEvRepo) GetContentByDocument(ctx context.Context, docID string) (string, *string, error) {
	return "", nil, nil
}
func (m *mockEvRepo) UpdateContent(ctx context.Context, docID string, extractedText string, contentJSON string) error {
	return nil
}
func (m *mockEvRepo) WordCountsForDocs(ctx context.Context, docIDs []string) (map[string]int, error) {
	return map[string]int{}, nil
}

type mockJobRepo struct {
	jobs []*entities.ProcessingJob
}

func (m *mockJobRepo) Create(ctx context.Context, job *entities.ProcessingJob) error {
	m.jobs = append(m.jobs, job)
	return nil
}
func (m *mockJobRepo) GetByDocumentID(ctx context.Context, docID string) (*entities.ProcessingJob, error) {
	for _, j := range m.jobs {
		if j.DocID == docID {
			return j, nil
		}
	}
	return nil, nil
}
func (m *mockJobRepo) GetByJobID(ctx context.Context, jobID string) (*entities.ProcessingJob, error) {
	for _, j := range m.jobs {
		if j.ID == jobID {
			return j, nil
		}
	}
	return nil, nil
}
func (m *mockJobRepo) ListQueued(ctx context.Context, limit int) ([]*entities.ProcessingJob, error) {
	return nil, nil
}
func (m *mockJobRepo) UpdateStatus(ctx context.Context, id string, status string, errMsg string) error {
	return nil
}

type mockTranscriber struct {
	lastReq providers.TranscribeRequest
}

func (m *mockTranscriber) Transcribe(ctx context.Context, req providers.TranscribeRequest) (providers.TranscribeResponse, error) {
	m.lastReq = req
	return providers.TranscribeResponse{Text: "Transcribed audio content successfully."}, nil
}
func (m *mockTranscriber) SupportsLocalFile() bool { return true }

func TestCaptureService_QueueCapture(t *testing.T) {
	docRepo := &mockDocRepo{}
	evRepo := &mockEvRepo{}
	jobRepo := &mockJobRepo{}
	meterSvc := metering.NewService(nil)
	trans := &mockTranscriber{}
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))

	svc := NewCaptureService(docRepo, evRepo, jobRepo, meterSvc, trans, log)

	// Verify SSRF block on local address
	_, _, err := svc.QueueCapture(context.Background(), "test-org", "http://127.0.0.1:8080/api", "detailed", nil)
	if err == nil {
		t.Fatal("expected SSRF url error, but got nil")
	}

	// Verify valid external URL queuing
	doc, job, err := svc.QueueCapture(context.Background(), "test-org", "https://wikipedia.org/wiki/Go_(programming_language)", "detailed", nil)
	if err != nil {
		t.Fatalf("failed valid queue: %v", err)
	}

	if doc.SourceURL == nil || *doc.SourceURL != "https://wikipedia.org/wiki/Go_(programming_language)" {
		t.Errorf("incorrect queued document source URL")
	}
	if job.Status != "queued" {
		t.Errorf("job is not queued status")
	}
}

// Re-capturing a URL must return the org's existing document rather than
// creating a second one.
func TestCaptureService_QueueCaptureDeduplicates(t *testing.T) {
	docRepo := &mockDocRepo{}
	jobRepo := &mockJobRepo{}
	svc := NewCaptureService(docRepo, &mockEvRepo{}, jobRepo, metering.NewService(nil), &mockTranscriber{},
		slog.New(slog.NewTextHandler(os.Stdout, nil)))

	const url = "https://wikipedia.org/wiki/Go_(programming_language)"

	first, _, err := svc.QueueCapture(context.Background(), "test-org", url, "detailed", nil)
	if err != nil {
		t.Fatalf("first capture failed: %v", err)
	}

	second, job, err := svc.QueueCapture(context.Background(), "test-org", url, "detailed", nil)
	if err != nil {
		t.Fatalf("second capture failed: %v", err)
	}

	if second.ID != first.ID {
		t.Errorf("re-capture created a new document %s, want the existing %s", second.ID, first.ID)
	}
	if len(docRepo.docs) != 1 {
		t.Errorf("stored %d documents, want 1", len(docRepo.docs))
	}
	if job == nil {
		t.Fatal("re-capture returned a nil job")
	}
}

// Dedup is scoped per org: two orgs capturing the same URL each get their own
// document.
func TestCaptureService_QueueCaptureDedupIsOrgScoped(t *testing.T) {
	docRepo := &mockDocRepo{}
	svc := NewCaptureService(docRepo, &mockEvRepo{}, &mockJobRepo{}, metering.NewService(nil), &mockTranscriber{},
		slog.New(slog.NewTextHandler(os.Stdout, nil)))

	const url = "https://wikipedia.org/wiki/Go_(programming_language)"

	a, _, err := svc.QueueCapture(context.Background(), "org-a", url, "detailed", nil)
	if err != nil {
		t.Fatalf("org-a capture failed: %v", err)
	}
	b, _, err := svc.QueueCapture(context.Background(), "org-b", url, "detailed", nil)
	if err != nil {
		t.Fatalf("org-b capture failed: %v", err)
	}

	if a.ID == b.ID {
		t.Error("two orgs captured the same URL and shared a document; dedup must be org-scoped")
	}
	if len(docRepo.docs) != 2 {
		t.Errorf("stored %d documents, want 2", len(docRepo.docs))
	}
}
