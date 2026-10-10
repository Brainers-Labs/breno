package services

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/ai/chunking"
	"company-brain/api/internal/ai/providers"
	appGraph "company-brain/api/internal/application/graph"
	"company-brain/api/internal/domain/entities"
	domainGraph "company-brain/api/internal/domain/graph"
)

// A document that is processed twice must end up with one extraction, not two.
// The stages before enrichment are careful about this already (stage 5b prunes
// the chunk vectors an edit or a re-capture orphaned); the mentions and edges
// were not, so a re-run added a second copy of every entity to the first, and
// the graph kept asserting relationships the text no longer supported.

// eventLog records the order of the writes the pipeline makes, which is the
// whole point: the previous extraction must be gone before the new one lands.
type eventLog []string

func (l *eventLog) add(s string) { *l = append(*l, s) }

func (l eventLog) indexOf(s string) int {
	for i, e := range l {
		if e == s {
			return i
		}
	}
	return -1
}

type fakeEntityRepo struct {
	log     *eventLog
	delErr  error
	created []*entities.AIEntity
}

func (r *fakeEntityRepo) Create(_ context.Context, e *entities.AIEntity) error {
	r.log.add("create-entity:" + e.Name)
	r.created = append(r.created, e)
	return nil
}
func (r *fakeEntityRepo) ListByDocument(context.Context, string) ([]*entities.AIEntity, error) {
	return r.created, nil
}
func (r *fakeEntityRepo) ListByJob(context.Context, string) ([]*entities.AIEntity, error) {
	return nil, nil
}
func (r *fakeEntityRepo) DeleteByDocument(_ context.Context, docID string) error {
	r.log.add("delete-entities:" + docID)
	return r.delErr
}
func (r *fakeEntityRepo) CountsForDocs(context.Context, []string) (map[string]int, error) {
	return nil, nil
}

type fakeRelationRepo struct {
	log     *eventLog
	delErr  error
	created []*entities.AIRelationship
}

func (r *fakeRelationRepo) Create(_ context.Context, rel *entities.AIRelationship) error {
	r.log.add("create-relationship:" + rel.RelationType)
	r.created = append(r.created, rel)
	return nil
}
func (r *fakeRelationRepo) ListByDocument(context.Context, string) ([]*entities.AIRelationship, error) {
	return r.created, nil
}
func (r *fakeRelationRepo) ListValidAt(context.Context, string, time.Time, int) ([]*entities.AIRelationship, error) {
	return nil, nil
}
func (r *fakeRelationRepo) DeleteByDocument(_ context.Context, docID string) error {
	r.log.add("delete-relationships:" + docID)
	return r.delErr
}

type fakeAnalysisRepo struct{ log *eventLog }

func (r *fakeAnalysisRepo) Upsert(context.Context, *entities.AIAnalysisResult) error {
	r.log.add("upsert-analysis")
	return nil
}
func (r *fakeAnalysisRepo) GetByDocument(context.Context, string) (*entities.AIAnalysisResult, error) {
	return nil, errors.New("no analysis")
}
func (r *fakeAnalysisRepo) SummariesForDocs(context.Context, []string) (map[string]string, error) {
	return nil, nil
}

// noopGraphRepo satisfies the graph store's interface by embedding it (nil) and
// overriding the three methods the projection actually calls: this test is
// about what reaches Postgres, and Neo4j is a derived copy of it.
type noopGraphRepo struct{ domainGraph.Repository }

func (noopGraphRepo) SyncDocument(context.Context, *entities.Document) error { return nil }
func (noopGraphRepo) SyncEntities(context.Context, *domainGraph.ProjectionVersion, []*entities.AIEntity) error {
	return nil
}
func (noopGraphRepo) SyncRelationships(context.Context, *domainGraph.ProjectionVersion, []*entities.AIRelationship) error {
	return nil
}

const extractionReply = `{
  "entities": [
    {"temp_id":"e1","entity_type":"PERSON","name":"Ada","description":"a person","confidence":0.9,"source_text":"Ada wrote it"},
    {"temp_id":"e2","entity_type":"ORG","name":"Analytical Engines","description":"a company","confidence":0.8,"source_text":"Analytical Engines"}
  ],
  "relationships": [
    {"from_temp_id":"e1","to_temp_id":"e2","relation_type":"WORKS_FOR","confidence":0.7,"source_text":"Ada at Analytical Engines"}
  ],
  "summary": "Ada at Analytical Engines",
  "metadata": {"chunk_id":"c1","extraction_notes":""}
}`

func newRerunPipeline(t *testing.T, p providers.ModelProvider) (*AIPipelineService, *eventLog, *fakeEntityRepo, *fakeRelationRepo) {
	t.Helper()
	log := &eventLog{}
	entRepo := &fakeEntityRepo{log: log}
	relRepo := &fakeRelationRepo{log: log}
	svc := &AIPipelineService{
		entityRepo:    entRepo,
		relationRepo:  relRepo,
		analysisRepo:  &fakeAnalysisRepo{log: log},
		projectionSvc: appGraph.NewProjectionService(appGraph.NewSyncService(noopGraphRepo{}), entRepo, relRepo, testLogger()),
		provider:      p,
		log:           testLogger(),
	}
	return svc, log, entRepo, relRepo
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
}

// The order is the guarantee: clear, then write. A run that writes first and
// clears after is a run that leaves the item with nothing.
func TestRerunClearsThePreviousExtractionBeforeWritingTheNewOne(t *testing.T) {
	svc, log, entRepo, relRepo := newRerunPipeline(t, &briefProvider{reply: extractionReply})
	doc := &entities.Document{ID: "doc-1", Title: "Notes", Tags: []string{"filed"}}
	job := &entities.ProcessingJob{ID: "job-1", DocID: "doc-1"}

	if w := svc.enrich(context.Background(), job, doc, []chunking.Chunk{{ID: "c1", Index: 0, Text: "Ada wrote it at Analytical Engines."}}, "text", time.Now()); w != "" {
		t.Fatalf("enrichment warning = %q, want none", w)
	}

	clearRel, clearEnt := log.indexOf("delete-relationships:doc-1"), log.indexOf("delete-entities:doc-1")
	firstWrite := log.indexOf("create-entity:Ada")
	if clearRel < 0 || clearEnt < 0 {
		t.Fatalf("the previous extraction was not cleared: %v", *log)
	}
	if firstWrite < 0 {
		t.Fatalf("the new extraction was not written: %v", *log)
	}
	if !(clearRel < firstWrite && clearEnt < firstWrite) {
		t.Errorf("clearing must happen before writing, got %v", *log)
	}
	if len(entRepo.created) != 2 || len(relRepo.created) != 1 {
		t.Errorf("wrote %d entities and %d relationships, want 2 and 1", len(entRepo.created), len(relRepo.created))
	}
}

// An enrichment that produced nothing must not destroy what is there: the
// item keeps the knowledge the last successful run extracted, and the run
// says so in its warning.
func TestFailedEnrichmentKeepsThePreviousExtraction(t *testing.T) {
	svc, log, _, _ := newRerunPipeline(t, &briefProvider{err: errors.New("503 from the provider")})
	doc := &entities.Document{ID: "doc-1", Title: "Notes"}
	job := &entities.ProcessingJob{ID: "job-1", DocID: "doc-1"}

	w := svc.enrich(context.Background(), job, doc, []chunking.Chunk{{ID: "c1", Index: 0, Text: "text"}}, "text", time.Now())
	if !strings.Contains(w, "not enriched") {
		t.Fatalf("warning = %q, want the not-enriched one", w)
	}
	if len(*log) != 0 {
		t.Errorf("a failed enrichment touched the previous extraction: %v", *log)
	}
}

// Same for a deployment with no model configured: it enriches nothing, so it
// clears nothing.
func TestEnrichmentWithoutAModelKeepsThePreviousExtraction(t *testing.T) {
	svc, log, _, _ := newRerunPipeline(t, nil)
	doc := &entities.Document{ID: "doc-1", Title: "Notes"}
	job := &entities.ProcessingJob{ID: "job-1", DocID: "doc-1"}

	if w := svc.enrich(context.Background(), job, doc, []chunking.Chunk{{ID: "c1", Index: 0, Text: "text"}}, "text", time.Now()); w == "" {
		t.Fatal("no model must warn")
	}
	if len(*log) != 0 {
		t.Errorf("a run with no model touched the previous extraction: %v", *log)
	}
}

// A cleanup that fails is reported, not fatal: the run still writes what it
// extracted, and the next re-run clears the leftovers.
func TestCleanupFailureIsReportedNotFatal(t *testing.T) {
	svc, log, entRepo, _ := newRerunPipeline(t, &briefProvider{reply: extractionReply})
	svc.relationRepo.(*fakeRelationRepo).delErr = errors.New("deadlock")
	doc := &entities.Document{ID: "doc-1", Title: "Notes", Tags: []string{"filed"}}
	job := &entities.ProcessingJob{ID: "job-1", DocID: "doc-1"}

	if w := svc.enrich(context.Background(), job, doc, []chunking.Chunk{{ID: "c1", Index: 0, Text: "text"}}, "text", time.Now()); w != "" {
		t.Fatalf("enrichment warning = %q, want none — a cleanup failure is not an enrichment failure", w)
	}
	if len(entRepo.created) == 0 {
		t.Error("a failed cleanup must not stop the extraction from being written")
	}
	if log.indexOf("create-entity:Ada") < 0 {
		t.Errorf("events = %v", *log)
	}
}

func TestReplaceExtractionReportsWhichTableFailed(t *testing.T) {
	log := &eventLog{}
	svc := &AIPipelineService{
		entityRepo:   &fakeEntityRepo{log: log, delErr: errors.New("nope")},
		relationRepo: &fakeRelationRepo{log: log},
	}
	err := svc.replaceExtraction(context.Background(), "doc-1")
	if err == nil || !strings.Contains(err.Error(), "clear entities") {
		t.Fatalf("err = %v, want the entity failure named", err)
	}
}

// A minimal deployment (or a test) may wire neither repository; clearing
// nothing must not be an error.
func TestReplaceExtractionWithoutRepositories(t *testing.T) {
	if err := (&AIPipelineService{}).replaceExtraction(context.Background(), "doc-1"); err != nil {
		t.Fatalf("err = %v", err)
	}
}
