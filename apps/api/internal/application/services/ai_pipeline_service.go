package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"company-brain/api/internal/ai/chunking"
	"company-brain/api/internal/ai/confidence"
	"company-brain/api/internal/ai/prompts"
	"company-brain/api/internal/ai/providers"
	"company-brain/api/internal/ai/schema"
	appGraph "company-brain/api/internal/application/graph"
	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/infrastructure/extractor"
	"company-brain/api/internal/observability/metrics"
	"company-brain/api/internal/observability/tracing"
	appErrors "company-brain/api/internal/shared/errors"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// AIPipelineService orchestrates the 14-stage AI extraction pipeline.
// It transforms a QUEUED document into structured knowledge (entities + relationships)
// persisted in PostgreSQL and Neo4j.
//
// This service is deliberately agnostic to any specific AI provider.
// It receives a providers.ModelProvider interface and delegates all LLM calls to it.
type AIPipelineService struct {
	docRepo        repositories.DocumentRepository
	evRepo         repositories.EvidenceRepository
	jobRepo        repositories.ProcessingJobRepository
	entityRepo     repositories.AIEntityRepository
	relationRepo   repositories.AIRelationshipRepository
	analysisRepo   repositories.AIAnalysisResultRepository
	projectionSvc  *appGraph.ProjectionService
	provider       providers.ModelProvider
	chunker        chunking.Chunker
	stored         StoredExtractor    // optional — reads files whose extraction was deferred
	embedIndexer   EvidenceIndexer    // optional — semantic retrieval indexing
	entityResolver EntityResolverPort // optional — canonical identity (035)
	capturer       URLCapturer        // optional — URL captures
	queue          repositories.ProcessingJobQueue
	retryBase      time.Duration
	retryCap       time.Duration
	lease          time.Duration
	wake           func()
	// chunkConcurrency is how many sections are embedded and analysed at once.
	chunkConcurrency int
	// maxAnalysed bounds how many sections get the full analysis (0 = default).
	maxAnalysed int
	log              *slog.Logger
}

// SetChunkConcurrency sets how many sections of one document are embedded and
// analysed at the same time (default DefaultChunkConcurrency, clamped to
// 1..MaxChunkConcurrency).
func (s *AIPipelineService) SetChunkConcurrency(n int) { s.chunkConcurrency = clampConcurrency(n) }

// SetMaxAnalysedSections sets how many sections of one document are analysed
// in full; the rest are still embedded and searchable. 0 keeps the default.
func (s *AIPipelineService) SetMaxAnalysedSections(n int) { s.maxAnalysed = n }

func (s *AIPipelineService) analysedLimit() int {
	if s.maxAnalysed > 0 {
		return s.maxAnalysed
	}
	return DefaultMaxAnalysedSections
}

func (s *AIPipelineService) concurrency() int { return clampConcurrency(s.chunkConcurrency) }

// StoredExtractor reads the text of an uploaded file whose extraction was
// deferred at upload (a scanned PDF, a recording). Satisfied by
// *DocumentIngestionService; an interface so tests can stub it.
type StoredExtractor interface {
	ExtractStored(ctx context.Context, doc *entities.Document) error
}

// SetStoredExtractor enables the background reading of deferred uploads.
func (s *AIPipelineService) SetStoredExtractor(e StoredExtractor) { s.stored = e }

// URLCapturer fetches a URL document's content into evidence. Satisfied by
// *CaptureService; an interface so tests can stub the network.
type URLCapturer interface {
	ProcessCapture(ctx context.Context, doc *entities.Document) error
}

func (s *AIPipelineService) SetCaptureService(cs *CaptureService) {
	if cs == nil {
		s.capturer = nil
		return
	}
	s.capturer = cs
}

// SetURLCapturer wires any URLCapturer (tests stub the fetcher with this).
func (s *AIPipelineService) SetURLCapturer(c URLCapturer) { s.capturer = c }

// ChunkPruner deletes chunk embeddings a re-index no longer produced: indexes
// >= keep on evidenceID, and every chunk of the document's other evidence
// rows. Optional on the EvidenceIndexer (search.EmbeddingService has it).
type ChunkPruner interface {
	PruneChunks(ctx context.Context, docID, evidenceID string, keep int) error
}

// EvidenceIndexer stores embeddings for evidence chunks so semantic retrieval
// can find them. Chunk-level (not whole-document): large documents exceed the
// embedding model's input cap, and passage vectors retrieve with far better
// precision. Satisfied by search.EmbeddingService.
type EvidenceIndexer interface {
	IndexEvidenceChunk(ctx context.Context, evidenceID string, chunkIndex int, chunkText string) error
}

// SetEvidenceIndexer wires embedding indexing into the pipeline. Without it,
// documents are extracted into the graph but never embedded, so semantic
// search can't retrieve them (only lexical/graph retrieval works).
func (s *AIPipelineService) SetEvidenceIndexer(ix EvidenceIndexer) {
	s.embedIndexer = ix
}

// EntityResolverPort maps a mention to its canonical entity id (035).
// Satisfied by graph.EntityResolver.
type EntityResolverPort interface {
	Resolve(ctx context.Context, orgID, entityType, name, description string, confidence float64) (string, error)
}

// SetEntityResolver wires canonical entity resolution into stage 12. Without
// it, mentions persist with no canonical identity and every surface form
// becomes its own graph node ("Go" ×19 measured live before 035).
func (s *AIPipelineService) SetEntityResolver(er EntityResolverPort) {
	s.entityResolver = er
}

func NewAIPipelineService(
	docRepo repositories.DocumentRepository,
	evRepo repositories.EvidenceRepository,
	jobRepo repositories.ProcessingJobRepository,
	entityRepo repositories.AIEntityRepository,
	relationRepo repositories.AIRelationshipRepository,
	analysisRepo repositories.AIAnalysisResultRepository,
	projectionSvc *appGraph.ProjectionService,
	provider providers.ModelProvider,
	chunker chunking.Chunker,
	log *slog.Logger,
) *AIPipelineService {
	svc := &AIPipelineService{
		docRepo:       docRepo,
		evRepo:        evRepo,
		jobRepo:       jobRepo,
		entityRepo:    entityRepo,
		relationRepo:  relationRepo,
		analysisRepo:  analysisRepo,
		projectionSvc: projectionSvc,
		provider:      provider,
		chunker:       chunker,
		retryBase:     DefaultRetryBase,
		retryCap:      DefaultRetryCap,
		lease:         DefaultJobLease,
		log:           log,
	}
	// The postgres job repository is also the lease queue (migration 089).
	if q, ok := jobRepo.(repositories.ProcessingJobQueue); ok {
		svc.queue = q
	}
	return svc
}

// ProcessJob claims one queued job and runs it — the entry point for direct
// callers. The background pool claims in batches (AIWorkerService) and calls
// RunClaimed. A job that is not queued, or is already held by another worker,
// returns ErrJobNotClaimable: claiming is atomic (FOR UPDATE SKIP LOCKED), so
// a manual trigger and the poller can never both run the same job.
func (s *AIPipelineService) ProcessJob(ctx context.Context, jobID string) error {
	if s.queue == nil {
		return errors.New("processing queue unavailable")
	}
	workerID := directWorkerLabel + "-" + uuid.NewString()
	job, err := s.queue.ClaimByID(ctx, jobID, workerID, s.lease)
	if err != nil {
		if errors.Is(err, appErrors.ErrNotFound) {
			return ErrJobNotClaimable
		}
		return err
	}
	return s.RunClaimed(ctx, job, workerID)
}

// RunClaimed runs a job the caller holds (claimed under workerID). The lease
// is renewed while the run lasts, so a long transcription is not mistaken for
// a dead worker; losing the lease (the reaper reclaimed it) cancels the run.
//
// Outcome: success completes the job (with an enrichment warning when only
// enrichment failed); a transient failure re-queues it with exponential
// backoff until max_attempts; a permanent failure, or the last attempt, marks
// the job and its document failed with the reason.
func (s *AIPipelineService) RunClaimed(ctx context.Context, job *entities.ProcessingJob, workerID string) error {
	start := time.Now()

	// Root span for this pipeline run. The worker pool has no HTTP request to
	// parent it, so the run gets its own trace root; the org id is an attribute
	// so a trace can be filtered per workspace.
	ctx, span := tracing.Start(ctx, "ingestion.pipeline")
	span.SetAttributes(
		attribute.String("brainers.org_id", job.OrgID),
		attribute.String("brainers.job_id", job.ID),
		attribute.String("brainers.doc_id", job.DocID),
		attribute.Int("brainers.attempt", job.Attempts),
	)
	defer span.End()

	// Engage the owning tenant for the rest of the pipeline so that, under RLS,
	// the worker can read/write this job's evidence and documents. processing_jobs
	// is not RLS-protected, so claiming the job works without an org set.
	if job.OrgID != "" {
		if orgUUID, perr := uuid.Parse(job.OrgID); perr == nil {
			ctx = postgres.WithOrgID(ctx, orgUUID)
		}
	}

	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	go s.keepLease(runCtx, cancelRun, job.ID, workerID)

	warning, runErr := s.execute(runCtx, job, start)

	// Record the outcome even if the parent context is being cancelled
	// (shutdown): an unrecorded outcome would leave the job to the reaper.
	outCtx := context.WithoutCancel(ctx)
	if runErr == nil {
		if err := s.queue.Complete(outCtx, job.ID, workerID, warning); err != nil {
			s.log.WarnContext(ctx, "could not complete job — lease lost?", "job_id", job.ID, "error", err)
			return err
		}
		s.setDocStatus(outCtx, job.DocID, "completed")
		metrics.CountIngestionJob("completed")
		s.log.InfoContext(ctx, "ai pipeline completed", "job_id", job.ID, "doc_id", job.DocID,
			"enrichment_warning", warning, "elapsed_ms", time.Since(start).Milliseconds())
		return nil
	}

	span.RecordError(runErr)
	span.SetStatus(codes.Error, runErr.Error())

	reason := runErr.Error()
	permanent := IsPermanent(runErr)
	var retryAt *time.Time
	switch {
	case ctx.Err() != nil:
		// Shutdown, not the job's fault: due again immediately.
		t := time.Now()
		retryAt = &t
	case !permanent && job.Attempts < job.MaxAttempts:
		t := time.Now().Add(Backoff(job.Attempts, s.retryBase, s.retryCap))
		retryAt = &t
	}
	if err := s.queue.Fail(outCtx, job.ID, workerID, reason, retryAt); err != nil {
		s.log.WarnContext(ctx, "could not record job failure — lease lost?", "job_id", job.ID, "error", err)
		return runErr
	}
	if retryAt != nil {
		s.setDocStatus(outCtx, job.DocID, "queued")
		metrics.CountIngestionJob("retried")
		s.log.WarnContext(ctx, "ai pipeline failed — will retry", "job_id", job.ID, "doc_id", job.DocID,
			"attempt", job.Attempts, "max_attempts", job.MaxAttempts, "retry_at", *retryAt, "error", runErr)
	} else {
		s.setDocStatus(outCtx, job.DocID, "failed")
		metrics.CountIngestionJob("failed")
		s.log.ErrorContext(ctx, "ai pipeline failed", "job_id", job.ID, "doc_id", job.DocID,
			"attempt", job.Attempts, "permanent", permanent, "error", runErr,
			"elapsed_ms", time.Since(start).Milliseconds())
	}
	return runErr
}

// keepLease renews the job's lease every third of its length until the run
// ends; if the lease is gone (reaped and possibly re-claimed elsewhere) the
// run is cancelled so two workers never keep processing one job.
func (s *AIPipelineService) keepLease(ctx context.Context, cancel context.CancelFunc, jobID, workerID string) {
	every := s.lease / 3
	if every <= 0 {
		every = time.Second
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.queue.RenewLease(ctx, jobID, workerID, s.lease); err != nil {
				if errors.Is(err, appErrors.ErrNotFound) {
					s.log.WarnContext(ctx, "job lease lost — cancelling run", "job_id", jobID)
					cancel()
					return
				}
				s.log.WarnContext(ctx, "job lease renewal failed", "job_id", jobID, "error", err)
			}
		}
	}
}

// execute runs capture (URL documents) and the pipeline for a claimed job,
// returning the enrichment warning on success.
func (s *AIPipelineService) execute(ctx context.Context, job *entities.ProcessingJob, start time.Time) (string, error) {
	doc, err := s.docRepo.GetByID(ctx, job.DocID)
	if err != nil {
		// Trashed or purged before it was processed: retrying can't help.
		if errors.Is(err, appErrors.ErrNotFound) {
			return "", Permanent(errors.New("the item was deleted before it could be processed"))
		}
		return "", fmt.Errorf("load document: %w", err)
	}

	// ── STAGE 1: Capture (URL documents) ─────────────────────────────────────
	// Fetch when nothing has been captured yet, or when a manual retry asked
	// for a re-fetch (force_capture). An automatic retry after a later-stage
	// failure reuses the captured text, so a transient embedding outage never
	// re-downloads or re-transcribes (and re-meters) a podcast.
	if doc.SourceURL != nil && *doc.SourceURL != "" {
		evidence, err := s.evRepo.ListByDocument(ctx, doc.ID)
		if err != nil {
			return "", fmt.Errorf("stage 1 — load evidence: %w", err)
		}
		if job.ForceCapture || len(evidence) == 0 {
			if s.capturer == nil {
				return "", Permanent(errors.New("stage 1 — document requires capture, but no capture service is configured"))
			}
			captureCtx, captureSpan := tracing.Start(ctx, "ingestion.capture")
			captureErr := s.capturer.ProcessCapture(captureCtx, doc)
			if captureErr != nil {
				captureSpan.RecordError(captureErr)
				captureSpan.SetStatus(codes.Error, captureErr.Error())
			}
			captureSpan.End()
			if captureErr != nil {
				return "", fmt.Errorf("stage 1 — capture: %w", captureErr)
			}
			if job.ForceCapture {
				if err := s.queue.ClearForceCapture(ctx, job.ID); err != nil {
					s.log.WarnContext(ctx, "could not clear force_capture", "job_id", job.ID, "error", err)
				}
			}
		}
	}

	s.setDocStatus(ctx, job.DocID, "processing")

	// ── STAGE 1b: Read an uploaded file whose extraction was deferred ────────
	// A scan or a recording is read here, in the background, not inside the
	// upload request. It does nothing for a document that already has text.
	if err := s.readDeferredUpload(ctx, doc); err != nil {
		return "", err
	}
	s.log.InfoContext(ctx, "ai pipeline started", "job_id", job.ID, "doc_id", job.DocID, "attempt", job.Attempts,
		"provider", s.providerName(), "prompt_version", prompts.Version)

	return s.runPipeline(ctx, job, start)
}

// readDeferredUpload extracts the text of an uploaded file whose reading was
// deferred. A server that cannot read scans or speech will not start to on a
// retry (permanent); anything else, such as a provider outage, is worth
// another attempt.
func (s *AIPipelineService) readDeferredUpload(ctx context.Context, doc *entities.Document) error {
	if s.stored == nil || (doc.SourceURL != nil && *doc.SourceURL != "") {
		return nil
	}
	if err := s.stored.ExtractStored(ctx, doc); err != nil {
		if errors.Is(err, extractor.ErrOCRUnavailable) || errors.Is(err, extractor.ErrTranscriptionUnavailable) {
			return Permanent(fmt.Errorf("stage 1b — %w", err))
		}
		return fmt.Errorf("stage 1b — read the file: %w", err)
	}
	return nil
}

func (s *AIPipelineService) providerName() string {
	if s.provider == nil {
		return "none"
	}
	return s.provider.Name()
}

// runPipeline makes the document searchable first, then enriches it.
//
// Stages 2–5b (text → chunks → embeddings) are what search needs; a failure
// there is a real failure (retried if transient). Enrichment — entities,
// relationships, graph, summary, tags — only needs the LLM, and its failure
// (no key, outage, unparseable output) must not take search down with it: the
// document completes, searchable, with an enrichment warning.
func (s *AIPipelineService) runPipeline(ctx context.Context, job *entities.ProcessingJob, start time.Time) (string, error) {
	docID := job.DocID

	// ── STAGE 2: Load extracted text from evidence (newest row) ─────────────
	evidenceList, err := s.evRepo.ListByDocument(ctx, docID)
	if err != nil {
		return "", fmt.Errorf("stage 2 — load evidence: %w", err)
	}
	if len(evidenceList) == 0 {
		return "", Permanent(fmt.Errorf("stage 2 — no extracted text found for document %s", docID))
	}
	evidence := evidenceList[0]

	// ── STAGE 3: Load document metadata ──────────────────────────────────────
	doc, err := s.docRepo.GetByID(ctx, docID)
	if err != nil {
		return "", fmt.Errorf("stage 3 — load document: %w", err)
	}

	// ── STAGE 4: Normalize whitespace ────────────────────────────────────────
	normalized := normalizeText(evidence.ExtractedText)
	if strings.TrimSpace(normalized) == "" {
		return "", Permanent(errors.New("stage 4 — document has no extractable text after normalization"))
	}

	// ── STAGE 5: Chunk document ───────────────────────────────────────────────
	_, chunkSpan := tracing.Start(ctx, "ingestion.chunk")
	chunks, err := s.chunker.Chunk(normalized)
	if err != nil {
		chunkSpan.RecordError(err)
		chunkSpan.SetStatus(codes.Error, err.Error())
		chunkSpan.End()
		return "", Permanent(fmt.Errorf("stage 5 — chunking failed: %w", err))
	}
	chunkSpan.SetAttributes(attribute.Int("brainers.chunk_count", len(chunks)))
	chunkSpan.End()
	s.log.InfoContext(ctx, "document chunked", "job_id", job.ID, "chunk_count", len(chunks))

	// ── STAGE 5b: Embed every chunk, then drop stale ones ────────────────────
	// Per-chunk: whole documents can exceed the embedding model's input cap,
	// and passage-level vectors retrieve with far better precision. An
	// embedding failure fails the run (and is retried): a "completed" item
	// that search cannot find is the failure this ordering exists to prevent.
	if s.embedIndexer != nil {
		embedCtx, embedSpan := tracing.Start(ctx, "ingestion.embed")
		embedSpan.SetAttributes(attribute.Int("brainers.chunk_count", len(chunks)))
		if err := s.embedChunks(embedCtx, evidence.ID, chunks); err != nil {
			embedSpan.RecordError(err)
			embedSpan.SetStatus(codes.Error, err.Error())
			embedSpan.End()
			return "", err
		}
		// An edit that shortened a note leaves vectors for chunk indexes the
		// new text no longer has (upserts only overwrite 0..n-1), and a
		// re-capture leaves the previous evidence row's vectors. Both would
		// keep answering with text that is gone.
		if p, ok := s.embedIndexer.(ChunkPruner); ok {
			if err := p.PruneChunks(embedCtx, docID, evidence.ID, len(chunks)); err != nil {
				embedSpan.RecordError(err)
				embedSpan.SetStatus(codes.Error, err.Error())
				embedSpan.End()
				return "", fmt.Errorf("stage 5b — pruning stale chunks: %w", err)
			}
		}
		embedSpan.End()
		s.log.InfoContext(ctx, "chunk embeddings indexed", "doc_id", docID, "chunks", len(chunks))
	}

	// ── STAGES 6–14: Enrichment ──────────────────────────────────────────────
	enrichCtx, enrichSpan := tracing.Start(ctx, "ingestion.enrich")
	warning := s.enrich(enrichCtx, job, doc, chunks, normalized, start)
	enrichSpan.End()
	return warning, nil
}

// embedChunks embeds every section, several at once (one call each used to run
// back to back, about 0.7 s per section). Any failure fails the run, and the
// lowest failing section is the one reported, so the message is deterministic.
func (s *AIPipelineService) embedChunks(ctx context.Context, evidenceID string, chunks []chunking.Chunk) error {
	errs := make([]error, len(chunks))
	runBounded(ctx, len(chunks), s.concurrency(), func(i int) {
		errs[i] = s.embedIndexer.IndexEvidenceChunk(ctx, evidenceID, chunks[i].Index, chunks[i].Text)
	})
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("stage 5b — embedding interrupted: %w", err)
	}
	for i, err := range errs {
		if err != nil {
			return fmt.Errorf("stage 5b — embedding chunk %d: %w", chunks[i].Index, err)
		}
	}
	return nil
}

// enrich runs extraction, graph projection, summary and auto-tagging. It
// never fails the job; it returns a user-facing warning when enrichment did
// not (fully) happen, which the job records and the document API exposes.
func (s *AIPipelineService) enrich(ctx context.Context, job *entities.ProcessingJob, doc *entities.Document, chunks []chunking.Chunk, normalized string, start time.Time) string {
	jobID, docID := job.ID, job.DocID
	if s.provider == nil {
		return "Searchable, but not enriched: no AI model is configured."
	}
	if len(chunks) == 0 {
		return ""
	}
	// Every section was embedded already; only the analysis is limited.
	totalSections := len(chunks)
	chunks = sampleSections(chunks, s.analysedLimit())
	sampledNote := ""
	if len(chunks) < totalSections {
		sampledNote = fmt.Sprintf("Fully searchable. Analysed %d of %d sections, spread evenly across the document.", len(chunks), totalSections)
		s.log.InfoContext(ctx, "long document: analysing a sample of its sections", "doc_id", docID, "analysed", len(chunks), "sections", totalSections)
	}

	var (
		allEntities      []*entities.AIEntity
		allRelationships []*entities.AIRelationship
		chunkScores      []confidence.Score
		totalTokens      int
		summaries        []string
	)
	var chunkFailures int
	var lastChunkErr error
	// The depth the capture was requested at shapes how each chunk is
	// summarised; uploads carry no capture metadata and use the default.
	depth := depthFromCaptureMetadata(doc.CaptureMetadata)

	// Sections are analysed a few at a time (they used to run strictly one after
	// another, 4-13 s each). Each result lands in its own slot and is merged
	// below in document order, so the output is the same as the sequential run.
	type chunkResult struct {
		entities []*entities.AIEntity
		rels     []*entities.AIRelationship
		score    confidence.Score
		tokens   int
		summary  string
		err      error
		ran      bool
	}
	results := make([]chunkResult, len(chunks))
	runBounded(ctx, len(chunks), s.concurrency(), func(i int) {
		r := &results[i]
		r.entities, r.rels, r.score, r.tokens, r.summary, r.err = s.processChunk(ctx, chunks[i], docID, jobID, doc.Title, depth)
		r.ran = true
	})
	if ctx.Err() != nil {
		return "Searchable, but enrichment was interrupted."
	}
	for i := range results {
		r := results[i]
		if !r.ran || r.err != nil {
			// A single bad chunk shouldn't sink enrichment — log and skip.
			chunkFailures++
			lastChunkErr = r.err
			if lastChunkErr == nil {
				lastChunkErr = errors.New("section was not processed")
			}
			s.log.WarnContext(ctx, "chunk enrichment failed — skipping", "job_id", jobID, "chunk_id", chunks[i].ID, "error", lastChunkErr)
			continue
		}
		allEntities = append(allEntities, r.entities...)
		allRelationships = append(allRelationships, r.rels...)
		chunkScores = append(chunkScores, r.score)
		totalTokens += r.tokens
		if r.summary != "" {
			summaries = append(summaries, r.summary)
		}
	}

	// Every chunk failed: the document is searchable (stage 5b) but produced
	// no knowledge. Report it rather than pretending enrichment happened.
	if chunkFailures == len(chunks) {
		s.log.ErrorContext(ctx, "enrichment failed for every chunk — document stays searchable",
			"job_id", jobID, "doc_id", docID, "chunks", len(chunks), "error", lastChunkErr)
		return fmt.Sprintf("Searchable, but not enriched: the AI model failed on all %d section(s) (%v).", len(chunks), lastChunkErr)
	}

	// ── STAGE 11b: Retire the item's previous extraction ─────────────────────
	// A re-run — a re-capture, an edit that re-indexes, a retry — extracts the
	// item again from scratch. The last run's mentions and edges are not a
	// second opinion to be added to; they are the previous answer, and leaving
	// them is how one document ends up mentioning the same person four times
	// and the graph keeps asserting a relationship the text no longer does.
	//
	// They go *here*, and not a line earlier: every path that could not produce
	// a replacement has already returned (no model, no chunks, every chunk
	// failed, interrupted mid-way), so an enrichment that failed leaves the
	// knowledge that was there untouched. Only a run with something to write
	// clears the way for it.
	if err := s.replaceExtraction(ctx, docID); err != nil {
		// Not fatal — the new mentions are still written — but the item may now
		// hold both extractions until a re-run clears them.
		s.log.WarnContext(ctx, "could not clear the item's previous extraction", "job_id", jobID, "doc_id", docID, "error", err)
	}

	// ── STAGE 12: Resolve canonical identity, then persist mentions ──────────
	// Resolution failures are non-fatal (the mention still persists with its
	// provenance) but logged: unresolved mentions fragment the graph.
	for _, entity := range allEntities {
		if s.entityResolver != nil && job.OrgID != "" {
			canonicalID, err := s.entityResolver.Resolve(ctx, job.OrgID, entity.EntityType, entity.Name, entity.Description, entity.ConfidenceScore)
			if err != nil {
				s.log.WarnContext(ctx, "entity resolution failed — mention persists unresolved",
					"name", entity.Name, "type", entity.EntityType, "error", err)
			} else {
				entity.CanonicalID = canonicalID
			}
		}
		if err := s.entityRepo.Create(ctx, entity); err != nil {
			s.log.WarnContext(ctx, "failed to persist entity", "name", entity.Name, "error", err)
		}
	}

	// ── STAGE 13: Persist relationships ──────────────────────────────────────
	for _, rel := range allRelationships {
		if err := s.relationRepo.Create(ctx, rel); err != nil {
			s.log.WarnContext(ctx, "failed to persist relationship", "type", rel.RelationType, "error", err)
		}
	}

	// ── STAGE 13b: Sync to Neo4j knowledge graph ─────────────────────────────
	s.syncToNeo4j(ctx, job, doc)

	// ── STAGE 14: Persist analysis result summary ─────────────────────────────
	overallConfidence := confidence.Aggregate(chunkScores)
	combinedSummary := s.briefFromSummaries(ctx, doc.Title, summaries, depth)

	// ── STAGE 14b: Auto-tag ──────────────────────────────────────────────────
	// One cheap call per document off the brief just computed. Only fills a
	// blank slate: a user who tagged at capture time curated their library
	// deliberately, and the machine does not edit their filing system.
	s.autoTagDocument(ctx, job.OrgID, docID, doc.Tags, doc.Title, combinedSummary, normalized)
	rawOutputJSON, _ := json.Marshal(map[string]interface{}{
		"entity_count":       len(allEntities),
		"relationship_count": len(allRelationships),
		"chunks_processed":   len(chunks),
		"chunks_failed":      chunkFailures,
		"total_tokens":       totalTokens,
	})

	analysis := &entities.AIAnalysisResult{
		ID:                uuid.New().String(),
		DocID:             docID,
		JobID:             jobID,
		Summary:           combinedSummary,
		EntityCount:       len(allEntities),
		RelationshipCount: len(allRelationships),
		EvidenceCount:     len(allEntities) + len(allRelationships),
		ConfidenceScore:   overallConfidence,
		ModelProvider:     s.provider.Name(),
		PromptVersion:     prompts.Version,
		TokensUsed:        totalTokens,
		ProcessingMs:      time.Since(start).Milliseconds(),
		RawOutput:         string(rawOutputJSON),
	}
	if err := s.analysisRepo.Upsert(ctx, analysis); err != nil {
		s.log.WarnContext(ctx, "failed to persist analysis result", "error", err)
	}

	s.log.InfoContext(ctx, "enrichment completed", "job_id", jobID, "doc_id", docID,
		"entities", len(allEntities), "relationships", len(allRelationships),
		"confidence", overallConfidence, "tokens_used", totalTokens)

	if chunkFailures > 0 {
		partly := fmt.Sprintf("Partly enriched: %d of %d section(s) could not be analysed.", chunkFailures, len(chunks))
		if sampledNote != "" {
			partly += " " + sampledNote
		}
		return partly
	}
	return sampledNote
}

// replaceExtraction clears the mentions and edges an earlier run wrote for this
// document, so a re-run replaces the item's extraction instead of adding a
// second copy of it to the first.
//
// Relationships are deleted explicitly even though ai_relationships' ends
// cascade from ai_entities (006), because the intent should be readable here
// and because it is the delete that also takes an edge whose mentions a full
// re-extraction happens to reproduce verbatim (same chunk, same ids — the
// cascade would leave it, the doc-scoped delete does not).
//
// No concurrent run can interleave: the queue's claim skips a document with a
// job already in flight and takes one job per document (jobClaim), so this
// clears exactly what the run before it wrote.
func (s *AIPipelineService) replaceExtraction(ctx context.Context, docID string) error {
	if s.relationRepo != nil {
		if err := s.relationRepo.DeleteByDocument(ctx, docID); err != nil {
			return fmt.Errorf("clear relationships: %w", err)
		}
	}
	if s.entityRepo != nil {
		if err := s.entityRepo.DeleteByDocument(ctx, docID); err != nil {
			return fmt.Errorf("clear entities: %w", err)
		}
	}
	return nil
}

// processChunk runs stages 6–11 for a single document chunk.
// briefFromSummaries reduces the per-section summaries into the document's
// brief — the text a card shows.
//
// Joining them is what we did before, and it read badly: chunking is our
// implementation detail, so each summary opens with "This chunk describes…" and
// the concatenation stutters through the same framing repeatedly. One extra
// model call turns them into a titled brief about the document.
//
// The join stays as the fallback. The brief is presentation: a rate limit or a
// provider blip must not throw away extraction that already succeeded, and a
// stuttering summary beats none.
func (s *AIPipelineService) briefFromSummaries(ctx context.Context, docTitle string, summaries []string, depth prompts.Depth) string {
	joined := strings.Join(summaries, " ")
	if len(summaries) == 0 {
		return ""
	}
	// A single section is already about the document, with nothing to merge.
	if len(summaries) == 1 {
		return joined
	}

	p := prompts.BuildBriefPrompt(docTitle, summaries, depth)
	resp, err := s.provider.Generate(ctx, providers.GenerateRequest{
		SystemPrompt: p.System,
		UserPrompt:   p.User,
	})
	if err != nil {
		s.log.WarnContext(ctx, "summary reduce failed — falling back to the joined section summaries",
			"doc_title", docTitle, "error", err)
		return joined
	}

	brief := strings.TrimSpace(resp.Content)
	if brief == "" {
		return joined
	}
	return brief
}

// depthFromCaptureMetadata reads the depth the capture was queued with. Any
// document without usable capture metadata — every direct upload — summarises
// at the default depth.
func depthFromCaptureMetadata(raw *string) prompts.Depth {
	if raw == nil || *raw == "" {
		return prompts.DepthDetailed
	}
	var meta struct {
		Depth string `json:"depth"`
	}
	if err := json.Unmarshal([]byte(*raw), &meta); err != nil {
		return prompts.DepthDetailed
	}
	return prompts.ParseDepth(meta.Depth)
}

func (s *AIPipelineService) processChunk(
	ctx context.Context,
	chunk chunking.Chunk,
	docID, jobID, docTitle string,
	depth prompts.Depth,
) ([]*entities.AIEntity, []*entities.AIRelationship, confidence.Score, int, string, error) {
	// The model's temp ids ("e1", "e2"...) only mean something inside the chunk that
	// produced them, and relationships are resolved against the same chunk's
	// entities, so the map is local. (It used to be shared across chunks, which
	// was harmless one chunk at a time and a data race with several at once.)
	tempIDToDBID := make(map[string]string)

	// STAGE 6: Build prompt
	prompt := prompts.BuildChunkPromptAtDepth(chunk.ID, docTitle, chunk.Text, depth)

	// STAGE 7: Call ModelProvider
	resp, err := s.provider.Generate(ctx, providers.GenerateRequest{
		SystemPrompt: prompt.System,
		UserPrompt:   prompt.User,
		// 6000, not 1500: Qwen writes richer entity descriptions than GLM and
		// a truncated response is unparseable ("unexpected end of JSON input"),
		// failing the whole chunk. qwen-plus supports 8K output tokens.
		MaxTokens:   6000,
		Temperature: 0.1, // low temperature for deterministic extraction
		JSONMode:    true,
	})
	if err != nil {
		return nil, nil, confidence.Score{}, 0, "", fmt.Errorf("stage 7 — model call: %w", err)
	}

	s.log.InfoContext(ctx, "model call completed",
		"chunk_id", chunk.ID,
		"tokens", resp.TotalTokens,
		"finish_reason", resp.FinishReason,
	)

	// STAGE 8 + 9: Parse JSON and validate schema
	extracted, err := schema.ParseAndValidate(resp.Content)
	validationPassed := err == nil
	if err != nil {
		s.log.WarnContext(ctx, "schema validation failed — continuing with partial extraction",
			"chunk_id", chunk.ID, "error", err)
		// Return a zero-confidence empty result rather than aborting
		return nil, nil, confidence.Score{}, resp.TotalTokens, "", fmt.Errorf("stage 9 — validation: %w", err)
	}

	// STAGE 10: Compute confidence
	score := confidence.Compute(extracted, validationPassed)

	// STAGE 11: Build persistent entity objects, resolving temp IDs to UUIDs
	now := time.Now()
	var dbEntities []*entities.AIEntity
	for _, e := range extracted.Entities {
		dbID := uuid.New().String()
		tempIDToDBID[e.TempID] = dbID
		dbEntities = append(dbEntities, &entities.AIEntity{
			ID:              dbID,
			DocID:           docID,
			JobID:           jobID,
			EntityType:      e.EntityType,
			Name:            e.Name,
			Description:     e.Description,
			ConfidenceScore: e.Confidence,
			SourceText:      e.SourceText,
			ChunkID:         chunk.ID,
			Metadata:        fmt.Sprintf(`{"prompt_version":"%s"}`, prompts.Version),
			CreatedAt:       now,
		})
	}

	var dbRelationships []*entities.AIRelationship
	for _, r := range extracted.Relationships {
		fromID, fromOK := tempIDToDBID[r.FromTempID]
		toID, toOK := tempIDToDBID[r.ToTempID]
		if !fromOK || !toOK {
			s.log.WarnContext(ctx, "skipping relationship — could not resolve entity IDs",
				"from", r.FromTempID, "to", r.ToTempID)
			continue
		}
		dbRelationships = append(dbRelationships, &entities.AIRelationship{
			ID:              uuid.New().String(),
			DocID:           docID,
			JobID:           jobID,
			FromEntityID:    fromID,
			ToEntityID:      toID,
			RelationType:    r.RelationType,
			ConfidenceScore: r.Confidence,
			SourceText:      r.SourceText,
			ChunkID:         chunk.ID,
			Metadata:        fmt.Sprintf(`{"prompt_version":"%s"}`, prompts.Version),
			CreatedAt:       now,
		})
	}

	return dbEntities, dbRelationships, score, resp.TotalTokens, extracted.Summary, nil
}

// syncToNeo4j projects the processed job knowledge to Neo4j.
func (s *AIPipelineService) syncToNeo4j(
	ctx context.Context,
	job *entities.ProcessingJob,
	doc *entities.Document,
) {
	if err := s.projectionSvc.ProjectJob(ctx, job, doc); err != nil {
		s.log.WarnContext(ctx, "neo4j sync: projection failed", "job_id", job.ID, "error", err)
	}
}

// getJobByID is a targeted job lookup by job ID.
// The domain repo uses doc ID as primary lookup; we add a direct lookup here.
func (s *AIPipelineService) getJobByID(ctx context.Context, jobID string) (*entities.ProcessingJob, error) {
	// Since the repo interface only exposes GetByDocumentID, we use a workaround:
	// We query the DB directly via the job repo interface's UpdateStatus as a probe,
	// but the cleaner fix is to extend the repository interface.
	// For MVP, the worker passes doc ID alongside job ID, so we use that.
	return s.jobRepo.GetByJobID(ctx, jobID)
}

// normalizeText collapses excessive whitespace while preserving paragraph breaks.
func normalizeText(text string) string {
	lines := strings.Split(text, "\n")
	var result []string
	for _, line := range lines {
		result = append(result, strings.TrimRight(line, " \t"))
	}
	return strings.Join(result, "\n")
}
