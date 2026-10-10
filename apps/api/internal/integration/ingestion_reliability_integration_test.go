package integration

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"company-brain/api/internal/ai/chunking"
	"company-brain/api/internal/ai/providers"
	"company-brain/api/internal/application/meetings"
	"company-brain/api/internal/application/meetings/zoom"
	appSearch "company-brain/api/internal/application/search"
	"company-brain/api/internal/application/services"
	"company-brain/api/internal/config"
	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/infrastructure/database/postgres"
	infraSearch "company-brain/api/internal/infrastructure/search"
	dochttp "company-brain/api/internal/interfaces/http"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Ingestion reliability (M1): job claiming, lease reaping, backoff, retry
// re-fetch, embeddings independent of enrichment, stale-chunk pruning, and
// Zoom account → workspace routing — against a real Postgres.

// ── stubs ────────────────────────────────────────────────────────────────

// erroringLLM fails every generation, like a missing key or an outage.
type erroringLLM struct{}

func (erroringLLM) Generate(context.Context, providers.GenerateRequest) (providers.GenerateResponse, error) {
	return providers.GenerateResponse{}, errors.New("llm unavailable: 401 invalid api key")
}
func (erroringLLM) Health(context.Context) error { return nil }
func (erroringLLM) Name() string                 { return "stub-llm" }

// fixedEmbedder returns a deterministic 1024-d vector, optionally slowly or
// failing.
type fixedEmbedder struct {
	delay time.Duration
	fail  bool
	calls atomic.Int64
}

func (e *fixedEmbedder) GenerateEmbedding(ctx context.Context, text string) ([]float64, error) {
	e.calls.Add(1)
	if e.delay > 0 {
		select {
		case <-time.After(e.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if e.fail {
		return nil, errors.New("embedding provider returned HTTP 503")
	}
	v := make([]float64, 1024)
	for i := range v {
		v[i] = float64((len(text)+i)%7) / 7
	}
	v[0] = 1
	return v, nil
}
func (e *fixedEmbedder) Name() string    { return "stub-embedder" }
func (e *fixedEmbedder) Version() string { return "1" }
func (e *fixedEmbedder) Dimensions() int { return 1024 }

// stubCapturer stands in for the network fetch of a URL capture.
type stubCapturer struct {
	evRepo  repositories.EvidenceRepository
	docRepo repositories.DocumentRepository
	text    string
	calls   atomic.Int64
}

func (c *stubCapturer) ProcessCapture(ctx context.Context, doc *entities.Document) error {
	c.calls.Add(1)
	doc.Status = "text_extracted"
	doc.Title = "Fetched article"
	if err := c.docRepo.Update(ctx, doc); err != nil {
		return err
	}
	return c.evRepo.Create(ctx, &entities.Evidence{ID: uuid.NewString(), DocID: doc.ID, ExtractedText: c.text, ConfidenceScore: 1, Metadata: `{}`})
}

// ── fixture ──────────────────────────────────────────────────────────────

type ingestFixture struct {
	pool     *pgxpool.Pool
	client   *postgres.Client
	org      uuid.UUID
	docRepo  repositories.DocumentRepository
	evRepo   repositories.EvidenceRepository
	jobRepo  repositories.ProcessingJobRepository
	queue    repositories.ProcessingJobQueue
	embedder *fixedEmbedder
	pipeline *services.AIPipelineService
}

func newIngestFixture(t *testing.T, embedder *fixedEmbedder) *ingestFixture {
	t.Helper()
	pool := testPool(t)
	client := &postgres.Client{Pool: pool}
	f := &ingestFixture{pool: pool, client: client, org: uuid.New(), embedder: embedder}
	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1, 'Ingest Reliability Org')`, f.org)
	t.Cleanup(func() {
		ctx := orgScope(f.org)
		_, _ = pool.Exec(ctx, `DELETE FROM evidence_chunk_embeddings WHERE evidence_id IN (SELECT e.id FROM evidence e JOIN documents d ON d.id = e.doc_id WHERE d.org_id = $1)`, f.org)
		_, _ = pool.Exec(ctx, `DELETE FROM processing_jobs WHERE doc_id IN (SELECT id FROM documents WHERE org_id = $1)`, f.org)
		_, _ = pool.Exec(ctx, `DELETE FROM evidence WHERE doc_id IN (SELECT id FROM documents WHERE org_id = $1)`, f.org)
		_, _ = pool.Exec(ctx, `DELETE FROM documents WHERE org_id = $1`, f.org)
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, f.org)
	})
	f.docRepo = postgres.NewDocumentRepository(client)
	f.evRepo = postgres.NewEvidenceRepository(client)
	f.jobRepo = postgres.NewProcessingJobRepository(client)
	f.queue = f.jobRepo.(repositories.ProcessingJobQueue)
	f.pipeline = services.NewAIPipelineService(
		f.docRepo, f.evRepo, f.jobRepo,
		postgres.NewAIEntityRepository(client), postgres.NewAIRelationshipRepository(client), postgres.NewAIAnalysisResultRepository(client),
		nil, erroringLLM{}, chunking.NewRecursiveChunker(chunking.DefaultConfig),
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	if embedder != nil {
		f.pipeline.SetEvidenceIndexer(appSearch.NewEmbeddingService(infraSearch.NewPostgresSearchRepository(client), embedder))
	}
	return f
}

func (f *ingestFixture) ctx() context.Context {
	return postgres.WithOrgID(context.Background(), f.org)
}

// seedDoc creates a document (optionally a URL capture), its evidence text
// (when text != ""), and a queued job.
func (f *ingestFixture) seedDoc(t *testing.T, text, sourceURL, status string) (*entities.Document, *entities.ProcessingJob) {
	t.Helper()
	ctx := f.ctx()
	doc := &entities.Document{ID: uuid.NewString(), OrgID: f.org.String(), Title: "Doc " + uuid.NewString()[:6], ContentHash: uuid.NewString(), Status: status}
	if sourceURL != "" {
		doc.SourceURL = &sourceURL
	}
	if err := f.docRepo.Create(ctx, doc); err != nil {
		t.Fatalf("create doc: %v", err)
	}
	if text != "" {
		if err := f.evRepo.Create(ctx, &entities.Evidence{ID: uuid.NewString(), DocID: doc.ID, ExtractedText: text, ConfidenceScore: 1, Metadata: `{}`}); err != nil {
			t.Fatalf("create evidence: %v", err)
		}
	}
	now := time.Now()
	job := &entities.ProcessingJob{ID: uuid.NewString(), DocID: doc.ID, OrgID: f.org.String(), Status: "queued", CreatedAt: now, UpdatedAt: now}
	if err := f.jobRepo.Create(ctx, job); err != nil {
		t.Fatalf("create job: %v", err)
	}
	return doc, job
}

func (f *ingestFixture) job(t *testing.T, id string) *entities.ProcessingJob {
	t.Helper()
	j, err := f.jobRepo.GetByJobID(context.Background(), id)
	if err != nil {
		t.Fatalf("load job: %v", err)
	}
	return j
}

func (f *ingestFixture) docStatus(t *testing.T, id string) string {
	t.Helper()
	var s string
	if err := f.pool.QueryRow(f.ctx(), `SELECT status FROM documents WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatalf("doc status: %v", err)
	}
	return s
}

func (f *ingestFixture) chunkCount(t *testing.T, docID string) (count, maxIndex int) {
	t.Helper()
	if err := f.pool.QueryRow(f.ctx(), `
		SELECT COUNT(*), COALESCE(MAX(ce.chunk_index), -1)
		FROM evidence_chunk_embeddings ce JOIN evidence e ON e.id = ce.evidence_id
		WHERE e.doc_id = $1 AND ce.embedding_vec IS NOT NULL`, docID).Scan(&count, &maxIndex); err != nil {
		t.Fatalf("chunk count: %v", err)
	}
	return count, maxIndex
}

// longText is several chunks long under chunking.DefaultConfig (~3200 chars).
func longText(paragraphs int) string {
	var b strings.Builder
	for i := 0; i < paragraphs; i++ {
		fmt.Fprintf(&b, "Section %d. %s\n\n", i, strings.Repeat(fmt.Sprintf("The quarterly launch checklist item %d needs an owner and a due date. ", i), 30))
	}
	return b.String()
}

// releaseForeign puts back jobs other tests left queued that a claim in this
// test happened to take.
func releaseForeign(t *testing.T, pool *pgxpool.Pool, ids []string) {
	if len(ids) == 0 {
		return
	}
	mustExec(t, context.Background(), pool, `UPDATE processing_jobs SET status='queued', worker_id='', lease_expires_at=NULL, attempts=GREATEST(attempts-1,0) WHERE id = ANY($1::uuid[])`, ids)
}

// ── tests ────────────────────────────────────────────────────────────────

// Concurrent claimers (pool workers, replicas, a manual trigger) must
// partition the queue: no job is ever handed to two of them.
func TestJobClaim_ConcurrentWorkersNeverShareAJob(t *testing.T) {
	f := newIngestFixture(t, nil)
	const jobs = 60
	mine := map[string]bool{}
	for i := 0; i < jobs; i++ {
		_, j := f.seedDoc(t, "text", "", "queued")
		mine[j.ID] = true
	}

	var mu sync.Mutex
	claimedBy := map[string]string{}
	var dupes []string
	var foreign []string
	var wg sync.WaitGroup
	start := make(chan struct{})
	for w := 0; w < 12; w++ {
		wg.Add(1)
		workerID := fmt.Sprintf("w%d", w)
		go func() {
			defer wg.Done()
			<-start
			for {
				got, err := f.queue.Claim(context.Background(), workerID, 2, time.Minute)
				if err != nil {
					t.Errorf("%s claim: %v", workerID, err)
					return
				}
				if len(got) == 0 {
					return
				}
				mu.Lock()
				for _, j := range got {
					if !mine[j.ID] {
						foreign = append(foreign, j.ID)
						continue
					}
					if prev, ok := claimedBy[j.ID]; ok {
						dupes = append(dupes, fmt.Sprintf("%s by %s and %s", j.ID, prev, workerID))
					}
					claimedBy[j.ID] = workerID
				}
				mu.Unlock()
			}
		}()
	}
	close(start)
	wg.Wait()
	releaseForeign(t, f.pool, foreign)

	if len(dupes) > 0 {
		t.Fatalf("%d job(s) claimed twice, e.g. %s", len(dupes), dupes[0])
	}
	if len(claimedBy) != jobs {
		t.Fatalf("claimed %d of %d jobs", len(claimedBy), jobs)
	}
	for id := range mine {
		j := f.job(t, id)
		if j.Status != "processing" || j.Attempts != 1 || j.LeaseExpiresAt == nil || j.WorkerID != claimedBy[id] {
			t.Fatalf("job %s after claim: status=%s attempts=%d lease=%v worker=%q (want %q)", id, j.Status, j.Attempts, j.LeaseExpiresAt, j.WorkerID, claimedBy[id])
		}
	}
}

// A manual trigger racing the poller: two ProcessJob calls on one job run it
// exactly once.
func TestProcessJob_ConcurrentTriggersRunOnce(t *testing.T) {
	emb := &fixedEmbedder{delay: 150 * time.Millisecond}
	f := newIngestFixture(t, emb)
	_, job := f.seedDoc(t, "A short note about the launch.", "", "queued")

	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = f.pipeline.ProcessJob(context.Background(), job.ID)
		}(i)
	}
	wg.Wait()

	ran := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ran++
		case errors.Is(err, services.ErrJobNotClaimable):
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ran != 1 || emb.calls.Load() != 1 {
		t.Fatalf("job ran %d time(s), embedder called %d time(s); want exactly once", ran, emb.calls.Load())
	}
	if j := f.job(t, job.ID); j.Status != "completed" || j.Attempts != 1 {
		t.Fatalf("job after run: status=%s attempts=%d", j.Status, j.Attempts)
	}
}

// A worker that died mid-job stops renewing its lease; the reaper puts the
// job back in the queue, or fails it once attempts are exhausted.
func TestReaper_ReclaimsLapsedLeases(t *testing.T) {
	f := newIngestFixture(t, nil)
	doc, job := f.seedDoc(t, "text", "", "processing")
	if _, err := f.queue.ClaimByID(context.Background(), job.ID, "dead-worker", time.Minute); err != nil {
		t.Fatalf("claim: %v", err)
	}
	// A live lease is left alone.
	if _, err := f.pipeline.ReapExpired(context.Background()); err != nil {
		t.Fatal(err)
	}
	if j := f.job(t, job.ID); j.Status != "processing" {
		t.Fatalf("reaper took a job with a live lease: %s", j.Status)
	}

	mustExec(t, context.Background(), f.pool, `UPDATE processing_jobs SET lease_expires_at = now() - interval '1 second' WHERE id = $1`, job.ID)
	if _, err := f.pipeline.ReapExpired(context.Background()); err != nil {
		t.Fatal(err)
	}
	j := f.job(t, job.ID)
	if j.Status != "queued" || j.WorkerID != "" || j.LeaseExpiresAt != nil || j.ErrorMessage == "" {
		t.Fatalf("reaped job: status=%s worker=%q lease=%v err=%q", j.Status, j.WorkerID, j.LeaseExpiresAt, j.ErrorMessage)
	}
	if s := f.docStatus(t, doc.ID); s != "queued" {
		t.Fatalf("doc status after reap = %s, want queued", s)
	}
	// The reclaimed job is claimable again.
	if _, err := f.queue.ClaimByID(context.Background(), job.ID, "new-worker", time.Minute); err != nil {
		t.Fatalf("reclaim: %v", err)
	}
	// The dead worker's late outcome is fenced off.
	if err := f.queue.Complete(context.Background(), job.ID, "dead-worker", ""); err == nil {
		t.Fatal("a worker that lost its lease could still complete the job")
	}

	// Last attempt timed out: failed with a reason, document failed.
	mustExec(t, context.Background(), f.pool, `UPDATE processing_jobs SET attempts = max_attempts, lease_expires_at = now() - interval '1 second' WHERE id = $1`, job.ID)
	if _, err := f.pipeline.ReapExpired(context.Background()); err != nil {
		t.Fatal(err)
	}
	j = f.job(t, job.ID)
	if j.Status != "failed" || !strings.Contains(j.ErrorMessage, "timed out") {
		t.Fatalf("exhausted reaped job: status=%s err=%q", j.Status, j.ErrorMessage)
	}
	if s := f.docStatus(t, doc.ID); s != "failed" {
		t.Fatalf("doc status = %s, want failed", s)
	}
}

// Transient failures re-queue with exponential backoff until max_attempts;
// permanent ones fail at once with their reason.
// An item trashed before its job runs fails once, for good — no retries.
func TestProcessJob_TrashedItemFailsWithoutRetry(t *testing.T) {
	f := newIngestFixture(t, &fixedEmbedder{})
	doc, job := f.seedDoc(t, "A note that was deleted before processing.", "", "queued")
	mustExec(t, f.ctx(), f.pool, `UPDATE documents SET deleted_at = now() WHERE id = $1`, doc.ID)

	if err := f.pipeline.ProcessJob(context.Background(), job.ID); err == nil {
		t.Fatal("want an error for a trashed item")
	}
	j := f.job(t, job.ID)
	if j.Status != "failed" || j.Attempts != 1 {
		t.Fatalf("status=%s attempts=%d, want failed after 1 attempt", j.Status, j.Attempts)
	}
	if !strings.Contains(j.ErrorMessage, "deleted") {
		t.Fatalf("error_message %q, want it to say the item was deleted", j.ErrorMessage)
	}
}

func TestBackoff_TransientRetriesThenFails(t *testing.T) {
	emb := &fixedEmbedder{fail: true}
	f := newIngestFixture(t, emb)
	f.pipeline.SetRetryPolicy(10*time.Minute, 6*time.Hour, 0)
	doc, job := f.seedDoc(t, "A note that cannot be embedded right now.", "", "queued")

	for _, step := range []struct {
		attempt   int
		wantDelay time.Duration
	}{{1, 10 * time.Minute}, {2, 20 * time.Minute}, {3, 40 * time.Minute}} {
		attempt, wantDelay := step.attempt, step.wantDelay
		mustExec(t, context.Background(), f.pool, `UPDATE processing_jobs SET attempts = $2, next_attempt_at = now() WHERE id = $1`, job.ID, attempt-1)
		before := time.Now()
		if err := f.pipeline.ProcessJob(context.Background(), job.ID); err == nil {
			t.Fatal("want an error from a failing embedder")
		}
		j := f.job(t, job.ID)
		if j.Status != "queued" || j.Attempts != attempt {
			t.Fatalf("attempt %d: status=%s attempts=%d, want queued/%d", attempt, j.Status, j.Attempts, attempt)
		}
		got := j.NextAttemptAt.Sub(before)
		if got < wantDelay-5*time.Second || got > wantDelay+5*time.Second {
			t.Fatalf("attempt %d: retry in %v, want ~%v", attempt, got, wantDelay)
		}
		if !strings.Contains(j.ErrorMessage, "embedding") {
			t.Fatalf("attempt %d: error_message %q", attempt, j.ErrorMessage)
		}
		if s := f.docStatus(t, doc.ID); s != "queued" {
			t.Fatalf("attempt %d: doc status %s, want queued while retrying", attempt, s)
		}
	}
	// Backing off: neither the pool nor a direct run may take it early.
	if got, _ := f.queue.Claim(context.Background(), "poller", 100, time.Minute); containsJob(got, job.ID) {
		t.Fatal("pool claimed a job before its next_attempt_at")
	}
	if err := f.pipeline.ProcessJob(context.Background(), job.ID); !errors.Is(err, services.ErrJobNotClaimable) {
		t.Fatalf("direct run of a backing-off job: %v, want ErrJobNotClaimable", err)
	}

	// Final attempt: failed for good.
	mustExec(t, context.Background(), f.pool, `UPDATE processing_jobs SET status='queued', worker_id='', attempts = max_attempts - 1, next_attempt_at = now() WHERE id = $1`, job.ID)
	_ = f.pipeline.ProcessJob(context.Background(), job.ID)
	if j := f.job(t, job.ID); j.Status != "failed" || j.ErrorMessage == "" {
		t.Fatalf("last attempt: status=%s err=%q, want failed with reason", j.Status, j.ErrorMessage)
	}
	if s := f.docStatus(t, doc.ID); s != "failed" {
		t.Fatalf("doc status %s, want failed", s)
	}

	// Permanent: nothing to read — fails on the first attempt.
	doc2, job2 := f.seedDoc(t, "   \n  ", "", "queued")
	_ = f.pipeline.ProcessJob(context.Background(), job2.ID)
	if j := f.job(t, job2.ID); j.Status != "failed" || j.Attempts != 1 || !strings.Contains(j.ErrorMessage, "no extractable text") {
		t.Fatalf("permanent failure: status=%s attempts=%d err=%q", j.Status, j.Attempts, j.ErrorMessage)
	}
	if s := f.docStatus(t, doc2.ID); s != "failed" {
		t.Fatalf("doc status %s, want failed", s)
	}
}

func containsJob(jobs []*entities.ProcessingJob, id string) bool {
	for _, j := range jobs {
		if j.ID == id {
			return true
		}
	}
	return false
}

// Retry re-runs the full path: a failed URL capture is re-fetched (not just
// its job reset), and the previous fetch's vectors are dropped.
func TestRetry_RefetchesURLCaptures(t *testing.T) {
	emb := &fixedEmbedder{}
	f := newIngestFixture(t, emb)
	capt := &stubCapturer{evRepo: f.evRepo, docRepo: f.docRepo, text: "Fresh article text from the source."}
	f.pipeline.SetURLCapturer(capt)

	doc, job := f.seedDoc(t, "Stale paywall text.", "https://example.com/article", "failed")
	// The earlier run embedded the stale text, then failed.
	var oldEv string
	_ = f.pool.QueryRow(f.ctx(), `SELECT id FROM evidence WHERE doc_id = $1`, doc.ID).Scan(&oldEv)
	mustExec(t, f.ctx(), f.pool, `INSERT INTO evidence_chunk_embeddings (evidence_id, chunk_index, chunk_text, model_name) VALUES ($1, 0, 'stale', 'x')`, oldEv)
	mustExec(t, context.Background(), f.pool, `UPDATE processing_jobs SET status='failed', attempts=5, error_message='capture failed (article): fetch returned HTTP 404' WHERE id = $1`, job.ID)

	// Re-capturing a healthy item does nothing; a failed one is re-queued.
	retried, ok, err := f.pipeline.RetryIfFailed(context.Background(), f.org.String(), doc.ID)
	if err != nil || !ok || retried == nil {
		t.Fatalf("RetryIfFailed: ok=%v err=%v", ok, err)
	}
	j := f.job(t, job.ID)
	if j.Status != "queued" || j.Attempts != 0 || !j.ForceCapture || j.ErrorMessage != "" {
		t.Fatalf("after retry: status=%s attempts=%d force=%v err=%q", j.Status, j.Attempts, j.ForceCapture, j.ErrorMessage)
	}
	if s := f.docStatus(t, doc.ID); s != "queued" {
		t.Fatalf("doc status %s, want queued", s)
	}

	if err := f.pipeline.ProcessJob(context.Background(), job.ID); err != nil {
		t.Fatalf("process: %v", err)
	}
	if capt.calls.Load() != 1 {
		t.Fatalf("capture ran %d time(s), want 1 (re-fetch on retry)", capt.calls.Load())
	}
	j = f.job(t, job.ID)
	if j.Status != "completed" || j.ForceCapture {
		t.Fatalf("after run: status=%s force=%v", j.Status, j.ForceCapture)
	}
	var staleLeft int
	_ = f.pool.QueryRow(f.ctx(), `SELECT COUNT(*) FROM evidence_chunk_embeddings WHERE evidence_id = $1`, oldEv).Scan(&staleLeft)
	if staleLeft != 0 {
		t.Fatalf("%d vector(s) of the superseded capture survived", staleLeft)
	}
	if n, _ := f.chunkCount(t, doc.ID); n == 0 {
		t.Fatal("re-fetched capture was not embedded")
	}
	if _, ok, _ := f.pipeline.RetryIfFailed(context.Background(), f.org.String(), doc.ID); ok {
		t.Fatal("RetryIfFailed re-queued a healthy item")
	}

	// An automatic retry (no force) after a later-stage failure reuses the
	// captured text: no second fetch (and no second transcription bill).
	doc2, job2 := f.seedDoc(t, "Already captured text.", "https://example.com/other", "queued")
	_ = doc2
	if err := f.pipeline.ProcessJob(context.Background(), job2.ID); err != nil {
		t.Fatalf("process: %v", err)
	}
	if capt.calls.Load() != 1 {
		t.Fatalf("auto-run re-fetched a capture that already had text (calls=%d)", capt.calls.Load())
	}
}

// With the LLM down (no key / outage) the document is still embedded and
// searchable: completed with an enrichment warning, not failed.
func TestEmbeddingsSurviveEnrichmentFailure(t *testing.T) {
	emb := &fixedEmbedder{}
	f := newIngestFixture(t, emb)
	doc, job := f.seedDoc(t, longText(6), "", "queued")

	if err := f.pipeline.ProcessJob(context.Background(), job.ID); err != nil {
		t.Fatalf("enrichment failure must not fail the job: %v", err)
	}
	if s := f.docStatus(t, doc.ID); s != "completed" {
		t.Fatalf("doc status %s, want completed", s)
	}
	j := f.job(t, job.ID)
	if j.Status != "completed" || !strings.Contains(j.EnrichmentWarning, "not enriched") {
		t.Fatalf("job: status=%s warning=%q", j.Status, j.EnrichmentWarning)
	}
	if n, _ := f.chunkCount(t, doc.ID); n < 2 {
		t.Fatalf("%d chunk vector(s) stored, want every chunk embedded", n)
	}
}

// Re-indexing an edited, now-shorter note leaves no stale tail chunks.
func TestReindex_DropsStaleTailChunks(t *testing.T) {
	emb := &fixedEmbedder{}
	f := newIngestFixture(t, emb)
	doc, job := f.seedDoc(t, longText(8), "", "queued")
	if err := f.pipeline.ProcessJob(context.Background(), job.ID); err != nil {
		t.Fatal(err)
	}
	before, _ := f.chunkCount(t, doc.ID)
	if before < 3 {
		t.Fatalf("fixture produced %d chunks; want several", before)
	}

	// The editor's save: content replaced, a new job queued.
	if err := f.evRepo.UpdateContent(f.ctx(), doc.ID, "Now just one short paragraph.", "null"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	job2 := &entities.ProcessingJob{ID: uuid.NewString(), DocID: doc.ID, OrgID: f.org.String(), Status: "queued", CreatedAt: now, UpdatedAt: now}
	if err := f.jobRepo.Create(context.Background(), job2); err != nil {
		t.Fatal(err)
	}
	if err := f.pipeline.ProcessJob(context.Background(), job2.ID); err != nil {
		t.Fatal(err)
	}
	after, maxIdx := f.chunkCount(t, doc.ID)
	if after != 1 || maxIdx != 0 {
		t.Fatalf("after re-index: %d chunk(s), max index %d; want 1 chunk at index 0 (was %d)", after, maxIdx, before)
	}
}

// Zoom recordings route to the workspace that linked the delivering account;
// unlinked accounts are rejected.
func TestZoomWebhook_RoutesByLinkedAccount(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	orgA, orgB := uuid.New(), uuid.New()
	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1, 'Zoom A'), ($2, 'Zoom B')`, orgA, orgB)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM zoom_accounts WHERE org_id = ANY($1)`, []uuid.UUID{orgA, orgB})
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = ANY($1)`, []uuid.UUID{orgA, orgB})
	})
	acctA := "zoomacct-" + uuid.NewString()[:8]
	store := zoom.NewAccountStore(pool)
	if err := store.SetAccount(ctx, orgA, "  "+acctA+" ", uuid.Nil); err != nil {
		t.Fatalf("link A: %v", err)
	}
	if err := store.SetAccount(ctx, orgB, acctA, uuid.Nil); !errors.Is(err, zoom.ErrAccountTaken) {
		t.Fatalf("org B linking A's account: err=%v, want ErrAccountTaken", err)
	}
	if got, _ := store.AccountForOrg(ctx, orgA); got != acctA {
		t.Fatalf("AccountForOrg = %q", got)
	}

	cfg := config.ZoomConfig{AccountID: "app", ClientID: "c", ClientSecret: "s", WebhookSecret: "whsec"}
	h := dochttp.NewZoomWebhookHandler(cfg, meetings.NewService(nil, nil, nil))
	h.SetAccounts(store)
	routed := make(chan uuid.UUID, 2)
	h.SetRecordingIngester(func(_ context.Context, org uuid.UUID, _ zoom.RecordingCompletedPayload, _ string) { routed <- org })

	send := func(account string) *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"event":"recording.completed","payload":{"account_id":%q,"object":{"uuid":"m1","topic":"Weekly sync: Q3","recording_files":[]}}}`, account)
		ts := fmt.Sprint(time.Now().Unix())
		mac := hmac.New(sha256.New, []byte(cfg.WebhookSecret))
		mac.Write([]byte("v0:" + ts + ":" + body))
		req := httptest.NewRequest(http.MethodPost, "/api/v1/integrations/zoom/webhook", bytes.NewBufferString(body))
		req.Header.Set("x-zm-request-timestamp", ts)
		req.Header.Set("x-zm-signature", "v0="+hex.EncodeToString(mac.Sum(nil)))
		rec := httptest.NewRecorder()
		h.Webhook(rec, req)
		return rec
	}

	if rec := send(acctA); rec.Code != http.StatusOK {
		t.Fatalf("linked account: %d %s", rec.Code, rec.Body.String())
	}
	select {
	case org := <-routed:
		if org != orgA {
			t.Fatalf("recording routed to %v, want org A %v", org, orgA)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("linked recording was not ingested")
	}

	if rec := send("zoomacct-unlinked"); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "ZOOM_ACCOUNT_NOT_LINKED") {
		t.Fatalf("unlinked account: %d %s", rec.Code, rec.Body.String())
	}
	select {
	case org := <-routed:
		t.Fatalf("unlinked recording ingested into %v", org)
	case <-time.After(150 * time.Millisecond):
	}

	// Unlinking stops routing.
	if err := store.SetAccount(ctx, orgA, "", uuid.Nil); err != nil {
		t.Fatal(err)
	}
	if rec := send(acctA); rec.Code != http.StatusNotFound {
		t.Fatalf("after unlink: %d", rec.Code)
	}
}
