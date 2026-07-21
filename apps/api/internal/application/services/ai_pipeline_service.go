package services

import (
	"context"
	"encoding/json"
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
	"github.com/google/uuid"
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
	embedIndexer   EvidenceIndexer    // optional — semantic retrieval indexing
	entityResolver EntityResolverPort // optional — canonical identity (035)
	captureSvc     *CaptureService    // optional
	log            *slog.Logger
}

func (s *AIPipelineService) SetCaptureService(cs *CaptureService) {
	s.captureSvc = cs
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
	return &AIPipelineService{
		docRepo:       docRepo,
		evRepo:        evRepo,
		jobRepo:       jobRepo,
		entityRepo:    entityRepo,
		relationRepo:  relationRepo,
		analysisRepo:  analysisRepo,
		projectionSvc: projectionSvc,
		provider:      provider,
		chunker:       chunker,
		log:           log,
	}
}

// ProcessJob runs the complete 14-stage pipeline for a single processing job.
func (s *AIPipelineService) ProcessJob(ctx context.Context, jobID string) error {
	start := time.Now()

	// ── STAGE 1: Load queued processing job ──────────────────────────────────
	job, err := s.getJobByID(ctx, jobID)
	if err != nil {
		return fmt.Errorf("stage 1 — load job: %w", err)
	}
	if job.Status != "queued" {
		return fmt.Errorf("stage 1 — job %s is not queued (status: %s)", jobID, job.Status)
	}

	// Engage the owning tenant for the rest of the pipeline so that, under RLS,
	// the worker can read/write this job's evidence and documents. processing_jobs
	// is not RLS-protected, so loading the job above works without an org set.
	if job.OrgID != "" {
		if orgUUID, perr := uuid.Parse(job.OrgID); perr == nil {
			ctx = postgres.WithOrgID(ctx, orgUUID)
		}
	}

	doc, err := s.docRepo.GetByID(ctx, job.DocID)
	if err != nil {
		return fmt.Errorf("stage 1 — load document: %w", err)
	}

	if doc.SourceURL != nil && *doc.SourceURL != "" && doc.Status == "queued" {
		if s.captureSvc == nil {
			return fmt.Errorf("stage 1 — document requires capture, but captureSvc is nil")
		}
		if err := s.captureSvc.ProcessCapture(ctx, doc); err != nil {
			// Terminal, like every later stage: leaving the job "queued" here
			// made the worker retry a doomed capture (bad credentials, dead
			// source) every tick forever, with no backoff — observed live as a
			// day-long 401 loop. Re-capturing the URL re-queues it deliberately.
			_ = s.jobRepo.UpdateStatus(ctx, jobID, "failed", err.Error())
			doc.Status = "failed"
			doc.UpdatedAt = time.Now()
			_ = s.docRepo.Update(ctx, doc)
			return fmt.Errorf("stage 1 — process capture: %w", err)
		}
	}

	s.log.Info("ai pipeline started",
		"job_id", jobID,
		"doc_id", job.DocID,
		"provider", s.provider.Name(),
		"prompt_version", prompts.Version,
	)

	// Mark job as processing
	if err := s.jobRepo.UpdateStatus(ctx, jobID, "processing", ""); err != nil {
		return fmt.Errorf("stage 1 — mark processing: %w", err)
	}

	pipelineErr := s.runPipeline(ctx, job, start)
	if pipelineErr != nil {
		s.log.Error("ai pipeline failed",
			"job_id", jobID,
			"doc_id", job.DocID,
			"error", pipelineErr,
			"elapsed_ms", time.Since(start).Milliseconds(),
		)
		_ = s.jobRepo.UpdateStatus(ctx, jobID, "failed", pipelineErr.Error())
		// Update document status to failed
		if doc, err := s.docRepo.GetByID(ctx, job.DocID); err == nil {
			doc.Status = "failed"
			doc.UpdatedAt = time.Now()
			_ = s.docRepo.Update(ctx, doc)
		}
		return pipelineErr
	}

	return nil
}

func (s *AIPipelineService) runPipeline(ctx context.Context, job *entities.ProcessingJob, start time.Time) error {
	jobID := job.ID
	docID := job.DocID

	// ── STAGE 2: Load extracted text from evidence ────────────────────────────
	evidenceList, err := s.evRepo.ListByDocument(ctx, docID)
	if err != nil || len(evidenceList) == 0 {
		return fmt.Errorf("stage 2 — no extracted text found for document %s", docID)
	}
	rawText := evidenceList[0].ExtractedText

	// ── STAGE 3: Load document metadata ──────────────────────────────────────
	doc, err := s.docRepo.GetByID(ctx, docID)
	if err != nil {
		return fmt.Errorf("stage 3 — load document: %w", err)
	}

	// ── STAGE 4: Normalize whitespace ────────────────────────────────────────
	normalized := normalizeText(rawText)
	if strings.TrimSpace(normalized) == "" {
		return fmt.Errorf("stage 4 — document has no extractable text after normalization")
	}

	// ── STAGE 5: Chunk document ───────────────────────────────────────────────
	chunks, err := s.chunker.Chunk(normalized)
	if err != nil {
		return fmt.Errorf("stage 5 — chunking failed: %w", err)
	}
	s.log.Info("document chunked", "job_id", jobID, "chunk_count", len(chunks))

	// ── STAGES 6–11: Per-chunk extraction loop ────────────────────────────────
	var (
		allEntities      []*entities.AIEntity
		allRelationships []*entities.AIRelationship
		chunkScores      []confidence.Score
		totalTokens      int
		summaries        []string
	)

	// tempID → persistent UUID mapping for relationship resolution across chunks
	tempIDToDBID := make(map[string]string)

	var chunkFailures int
	var lastChunkErr error
	// The depth the capture was requested at shapes how each chunk is
	// summarised; uploads carry no capture metadata and use the default.
	depth := depthFromCaptureMetadata(doc.CaptureMetadata)

	for _, chunk := range chunks {
		chunkEntities, chunkRels, chunkScore, tokens, summary, err := s.processChunk(ctx, chunk, docID, jobID, doc.Title, depth, tempIDToDBID)
		if err != nil {
			// A single bad chunk shouldn't sink the job — log and skip. But we
			// count failures so a wholesale extraction failure (e.g. a bad LLM
			// key or an outage) is surfaced below, not silently "completed".
			chunkFailures++
			lastChunkErr = err
			s.log.Warn("chunk processing failed — skipping",
				"job_id", jobID, "chunk_id", chunk.ID, "error", err)
			continue
		}
		allEntities = append(allEntities, chunkEntities...)
		allRelationships = append(allRelationships, chunkRels...)
		chunkScores = append(chunkScores, chunkScore)
		totalTokens += tokens
		if summary != "" {
			summaries = append(summaries, summary)
		}
	}

	// If every chunk failed extraction, the document produced no knowledge —
	// that is a failure, not a success. Marking it "completed" (as this
	// pipeline used to) hid a dead/misconfigured LLM behind a green status.
	if len(chunks) > 0 && chunkFailures == len(chunks) {
		msg := fmt.Sprintf("extraction failed for all %d chunk(s): %v", len(chunks), lastChunkErr)
		if err := s.jobRepo.UpdateStatus(ctx, jobID, "failed", msg); err != nil {
			s.log.Error("failed to mark job failed after total extraction failure", "job_id", jobID, "error", err)
		}
		doc.Status = "failed"
		doc.UpdatedAt = time.Now()
		_ = s.docRepo.Update(ctx, doc)
		s.log.Error("ai pipeline failed — no chunks extracted", "job_id", jobID, "doc_id", docID, "chunks", len(chunks))
		return fmt.Errorf("ai pipeline: %s", msg)
	}

	// ── STAGE 12: Resolve canonical identity, then persist mentions ──────────
	// Resolution failures are non-fatal (the mention still persists with its
	// provenance) but logged: unresolved mentions fragment the graph.
	for _, entity := range allEntities {
		if s.entityResolver != nil && job.OrgID != "" {
			canonicalID, err := s.entityResolver.Resolve(ctx, job.OrgID, entity.EntityType, entity.Name, entity.Description, entity.ConfidenceScore)
			if err != nil {
				s.log.Warn("entity resolution failed — mention persists unresolved",
					"name", entity.Name, "type", entity.EntityType, "error", err)
			} else {
				entity.CanonicalID = canonicalID
			}
		}
		if err := s.entityRepo.Create(ctx, entity); err != nil {
			s.log.Warn("failed to persist entity", "name", entity.Name, "error", err)
		}
	}

	// ── STAGE 13: Persist relationships ──────────────────────────────────────
	for _, rel := range allRelationships {
		if err := s.relationRepo.Create(ctx, rel); err != nil {
			s.log.Warn("failed to persist relationship", "type", rel.RelationType, "error", err)
		}
	}

	// ── STAGE 13b: Sync to Neo4j knowledge graph ─────────────────────────────
	s.syncToNeo4j(ctx, job, doc)

	// ── STAGE 13c: Index evidence embeddings for semantic retrieval ──────────
	// Non-fatal: entities/graph are already persisted and lexical retrieval
	// still works without vectors — but log loudly, because silent embedding
	// failures leave semantic search returning nothing.
	// Per-chunk, reusing the stage-5 chunks: whole documents can exceed the
	// embedding model's 8K-token input cap (observed live with 50K-char audit
	// reports), and passage-level vectors retrieve with far better precision.
	if s.embedIndexer != nil {
		evidenceID := evidenceList[0].ID
		var embedFailures int
		for _, chunk := range chunks {
			if err := s.embedIndexer.IndexEvidenceChunk(ctx, evidenceID, chunk.Index, chunk.Text); err != nil {
				embedFailures++
				s.log.Error("chunk embedding indexing failed — semantic search will miss this passage",
					"evidence_id", evidenceID, "doc_id", docID, "chunk", chunk.Index, "error", err)
			}
		}
		if embedFailures == 0 {
			s.log.Info("chunk embeddings indexed", "doc_id", docID, "chunks", len(chunks))
		}
	}

	// ── STAGE 14: Persist analysis result summary ─────────────────────────────
	overallConfidence := confidence.Aggregate(chunkScores)
	combinedSummary := s.briefFromSummaries(ctx, doc.Title, summaries, depth)

	// ── STAGE 14b: Auto-tag ──────────────────────────────────────────────────
	// One cheap call per document off the brief just computed. Only fills a
	// blank slate: a user who tagged at capture time curated their library
	// deliberately, and the machine does not edit their filing system.
	// Non-fatal like every presentation stage — extraction that succeeded is
	// never thrown away over a tagging blip.
	s.autoTagDocument(ctx, job.OrgID, docID, doc.Tags, doc.Title, combinedSummary, normalized)
	rawOutputJSON, _ := json.Marshal(map[string]interface{}{
		"entity_count":       len(allEntities),
		"relationship_count": len(allRelationships),
		"chunks_processed":   len(chunks),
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
		s.log.Warn("failed to persist analysis result", "error", err)
	}

	// Mark job completed
	if err := s.jobRepo.UpdateStatus(ctx, jobID, "completed", ""); err != nil {
		return fmt.Errorf("stage 14 — mark completed: %w", err)
	}

	// Update document status to completed
	doc.Status = "completed"
	doc.UpdatedAt = time.Now()
	_ = s.docRepo.Update(ctx, doc)

	s.log.Info("ai pipeline completed",
		"job_id", jobID,
		"doc_id", docID,
		"entities", len(allEntities),
		"relationships", len(allRelationships),
		"confidence", overallConfidence,
		"tokens_used", totalTokens,
		"elapsed_ms", time.Since(start).Milliseconds(),
	)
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
		s.log.Warn("summary reduce failed — falling back to the joined section summaries",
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
	tempIDToDBID map[string]string,
) ([]*entities.AIEntity, []*entities.AIRelationship, confidence.Score, int, string, error) {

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

	s.log.Info("model call completed",
		"chunk_id", chunk.ID,
		"tokens", resp.TotalTokens,
		"finish_reason", resp.FinishReason,
	)

	// STAGE 8 + 9: Parse JSON and validate schema
	extracted, err := schema.ParseAndValidate(resp.Content)
	validationPassed := err == nil
	if err != nil {
		s.log.Warn("schema validation failed — continuing with partial extraction",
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
			s.log.Warn("skipping relationship — could not resolve entity IDs",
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
		s.log.Warn("neo4j sync: projection failed", "job_id", job.ID, "error", err)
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
