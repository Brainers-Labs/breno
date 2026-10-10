package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"company-brain/api/internal/application/dto"
	"company-brain/api/internal/application/services"
	"company-brain/api/internal/application/spaces"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// ProcessingHandler exposes AI processing control and result endpoints.
//
// Security note: API keys, internal prompts, chain-of-thought, and raw model
// internals are never returned to clients. Only structured, validated results
// are served through these endpoints.
type ProcessingHandler struct {
	pipeline     *services.AIPipelineService
	docRepo      repositories.DocumentRepository
	jobRepo      repositories.ProcessingJobRepository
	entityRepo   repositories.AIEntityRepository
	relationRepo repositories.AIRelationshipRepository
	analysisRepo repositories.AIAnalysisResultRepository
	spaces       *spaces.Service // optional — per-item write check on bulk actions
	access       *access.Checker // optional — sensitivity labels on bulk actions
	log          *slog.Logger
}

// SetSpaces enables the knowledge write rule (spaces.WriteRule) on bulk
// actions: items the caller can't change are rejected, not queued.
func (h *ProcessingHandler) SetSpaces(s *spaces.Service) { h.spaces = s }

// SetAccess applies the shared read rule (spaces + sensitivity) to bulk actions.
func (h *ProcessingHandler) SetAccess(c *access.Checker) { h.access = c }

func NewProcessingHandler(
	pipeline *services.AIPipelineService,
	docRepo repositories.DocumentRepository,
	jobRepo repositories.ProcessingJobRepository,
	entityRepo repositories.AIEntityRepository,
	relationRepo repositories.AIRelationshipRepository,
	analysisRepo repositories.AIAnalysisResultRepository,
	log *slog.Logger,
) *ProcessingHandler {
	return &ProcessingHandler{
		pipeline:     pipeline,
		docRepo:      docRepo,
		jobRepo:      jobRepo,
		entityRepo:   entityRepo,
		relationRepo: relationRepo,
		analysisRepo: analysisRepo,
		log:          log,
	}
}

// TriggerProcessing handles POST /api/v1/processing/run/{documentId} — the
// Retry button. It re-runs the document's whole path: the latest job is reset
// (attempts, error and warning cleared), the document returns to "queued",
// and a URL capture is re-fetched. The job is then claimed by the worker pool
// (FOR UPDATE SKIP LOCKED), never run directly here, so a retry and the
// poller cannot process the same job twice.
//
// Retryable: a failed document or job, a queued job (made due now), or a
// completed job carrying an enrichment warning (re-enrich). A running job or
// a cleanly completed one is reported as-is.
func (h *ProcessingHandler) TriggerProcessing(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	docID := chi.URLParam(r, "documentId")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	doc, err := h.docRepo.GetByIDForOrg(ctx, docID, orgID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "no processing job found for document", nil)
		return
	}
	job, err := h.jobRepo.GetByDocumentID(ctx, docID)
	if err == nil && job.OrgID != orgID {
		// The job row carries its own OrgID; a mismatch means another
		// tenant's document. 404, not 403: existence is not leaked.
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "no processing job found for document", nil)
		return
	}
	if err == nil {
		retryable := doc.Status == "failed" || job.Status == "failed" || job.Status == "queued" ||
			(job.Status == "completed" && job.EnrichmentWarning != "")
		if !retryable {
			response.JSON(w, http.StatusOK, dto.TriggerProcessingResponse{
				JobID:      job.ID,
				DocumentID: docID,
				Status:     job.Status,
				Message:    "job is already " + job.Status,
			}, nil)
			return
		}
	}
	if h.pipeline == nil {
		response.Error(w, http.StatusServiceUnavailable, "PROCESSING_UNAVAILABLE", "processing is not configured", nil)
		return
	}

	job, err = h.pipeline.RetryDocument(ctx, orgID, docID)
	switch {
	case errors.Is(err, services.ErrJobInFlight):
		response.JSON(w, http.StatusOK, dto.TriggerProcessingResponse{
			JobID: job.ID, DocumentID: docID, Status: "processing", Message: "job is already processing",
		}, nil)
		return
	case err != nil:
		h.log.Error("retry failed", "doc_id", docID, "error", err)
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to queue a retry", nil)
		return
	}

	response.JSON(w, http.StatusAccepted, dto.TriggerProcessingResponse{
		JobID:      job.ID,
		DocumentID: docID,
		Status:     "queued",
		Message:    "Queued to run again",
	}, nil)
}

// MaxBulkActionItems bounds one bulk-action request (PE audit item 10: "up
// to 100 pieces of content at once").
const MaxBulkActionItems = 100

// BulkActionResult is the per-document outcome of a bulk action — accepted
// or rejected, mirroring the bulk-capture pattern (partial success, not
// all-or-nothing).
type BulkActionResult struct {
	DocumentID string `json:"document_id"`
	Status     string `json:"status"` // "queued" | "rejected"
	Error      string `json:"error,omitempty"`
}

// BulkAction handles POST /api/v1/documents/bulk-action
// {ids: [...], action: "summarize" | "tag" | "connect"}.
//
// "summarize" and "connect" both re-queue the same full processing job:
// chunking, entity/relationship extraction (the connections a document
// shows), embeddings, and the summary all happen together in one pipeline
// pass (ai_pipeline_service.go) — the pipeline has no separate "just the
// connections" or "just the summary" stage to trigger independently, so
// presenting them as two different mechanisms would be dishonest. "tag"
// is the one genuinely separable action: AIPipelineService.RetagDocument
// re-tags from the document's already-computed summary without a full
// re-process, and — unlike the automatic pipeline's tagging — replaces
// existing tags rather than skipping already-tagged documents, since this
// is a deliberate user request.
func (h *ProcessingHandler) BulkAction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	var req struct {
		IDs    []string `json:"ids"`
		Action string   `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "unable to parse request JSON", nil)
		return
	}
	if req.Action != "summarize" && req.Action != "tag" && req.Action != "connect" {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "action must be one of: summarize, tag, connect", nil)
		return
	}
	if len(req.IDs) == 0 {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "ids is required", nil)
		return
	}
	if len(req.IDs) > MaxBulkActionItems {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", fmt.Sprintf("too many ids: %d exceeds the limit of %d", len(req.IDs), MaxBulkActionItems), nil)
		return
	}

	var readable map[string]bool
	if h.access != nil {
		rc := types.FromContext(ctx)
		var id *types.Identity
		if rc != nil {
			id = rc.Identity
		}
		var err error
		readable, err = h.access.ReadableDocs(ctx, access.CallerFromIdentity(id), req.IDs)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not check access", nil)
			return
		}
	}

	bgCtx := context.WithoutCancel(r.Context())
	results := make([]BulkActionResult, 0, len(req.IDs))
	for _, id := range req.IDs {
		docID := id
		if readable != nil && !readable[docID] {
			results = append(results, BulkActionResult{DocumentID: docID, Status: "rejected", Error: "document not found"})
			continue
		}
		if h.spaces != nil {
			if _, perr := uuid.Parse(docID); perr != nil {
				results = append(results, BulkActionResult{DocumentID: docID, Status: "rejected", Error: "document not found"})
				continue
			}
			access, aerr := h.spaces.DocumentAccess(ctx, orgID, docID, userIDFromRequest(r), workspaceRole(r), isOrgAdmin(r))
			if aerr != nil || !access.Readable {
				results = append(results, BulkActionResult{DocumentID: docID, Status: "rejected", Error: "document not found"})
				continue
			}
			if !access.Writable {
				results = append(results, BulkActionResult{DocumentID: docID, Status: "rejected", Error: "you can't change this item"})
				continue
			}
		}

		if req.Action == "tag" {
			if _, err := h.docRepo.GetByIDForOrg(ctx, docID, orgID); err != nil {
				results = append(results, BulkActionResult{DocumentID: docID, Status: "rejected", Error: "document not found"})
				continue
			}
			go func() {
				if err := h.pipeline.RetagDocument(bgCtx, orgID, docID); err != nil {
					h.log.Warn("bulk tag failed", "doc_id", docID, "error", err)
				}
			}()
			results = append(results, BulkActionResult{DocumentID: docID, Status: "queued"})
			continue
		}

		// "summarize" / "connect": re-queue the full processing job, same
		// reset-and-trigger logic as TriggerProcessing above.
		job, err := h.jobRepo.GetByDocumentID(ctx, docID)
		if err != nil || job.OrgID != orgID {
			results = append(results, BulkActionResult{DocumentID: docID, Status: "rejected", Error: "no processing job found for document"})
			continue
		}
		if job.Status != "queued" && job.Status != "failed" {
			// Already mid-pipeline or done — not an error, just nothing new
			// to queue; still reported as accepted so the caller doesn't
			// treat "already processing" as a failure.
			results = append(results, BulkActionResult{DocumentID: docID, Status: "queued"})
			continue
		}
		// Same full-path reset as TriggerProcessing; the worker pool claims
		// the job, so nothing runs here.
		if h.pipeline == nil {
			results = append(results, BulkActionResult{DocumentID: docID, Status: "rejected", Error: "processing is not configured"})
			continue
		}
		if _, err := h.pipeline.RetryDocument(ctx, orgID, docID); err != nil && !errors.Is(err, services.ErrJobInFlight) {
			results = append(results, BulkActionResult{DocumentID: docID, Status: "rejected", Error: "failed to reset job"})
			continue
		}
		results = append(results, BulkActionResult{DocumentID: docID, Status: "queued"})
	}

	response.JSON(w, http.StatusOK, results, nil)
}

// GetProcessingStatus handles GET /api/v1/processing/status/{jobId}
func (h *ProcessingHandler) GetProcessingStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	jobID := chi.URLParam(r, "jobId")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	job, err := h.jobRepo.GetByJobID(ctx, jobID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "job not found", nil)
		return
	}
	if job.OrgID != orgID {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "job not found", nil)
		return
	}

	response.JSON(w, http.StatusOK, dto.ProcessingStatusResponse{
		JobID:      job.ID,
		DocumentID: job.DocID,
		Status:     job.Status,
		LastError:  job.ErrorMessage,
	}, nil)
}

// GetDocumentAnalysis handles GET /api/v1/documents/{id}/analysis
// Returns structured extraction results. Never returns raw AI internals.
func (h *ProcessingHandler) GetDocumentAnalysis(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	docID := chi.URLParam(r, "id")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	// analysisRepo/jobRepo below aren't org-scoped by themselves — confirm
	// the document belongs to the caller's org first. 404 either way:
	// existence is not leaked.
	if _, err := h.docRepo.GetByIDForOrg(ctx, docID, orgID); err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "no analysis found for document", nil)
		return
	}

	// Check analysis result
	analysis, err := h.analysisRepo.GetByDocument(ctx, docID)
	if err != nil {
		// Check job status to give informative error
		job, jobErr := h.jobRepo.GetByDocumentID(ctx, docID)
		if jobErr != nil {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "no analysis found for document", nil)
			return
		}
		response.JSON(w, http.StatusAccepted, dto.AnalysisResponse{
			DocumentID: docID,
			JobID:      job.ID,
			Status:     job.Status,
			Summary:    "Processing in progress...",
		}, nil)
		return
	}

	// Load entities
	entityList, _ := h.entityRepo.ListByDocument(ctx, docID)
	var entities []dto.EntityDTO
	for _, e := range entityList {
		entities = append(entities, dto.EntityDTO{
			ID:              e.ID,
			EntityType:      e.EntityType,
			Name:            e.Name,
			Description:     e.Description,
			ConfidenceScore: e.ConfidenceScore,
			SourceText:      e.SourceText,
			ChunkID:         e.ChunkID,
		})
	}

	// Load relationships
	relList, _ := h.relationRepo.ListByDocument(ctx, docID)
	var rels []dto.RelationshipDTO
	for _, r := range relList {
		rels = append(rels, dto.RelationshipDTO{
			ID:              r.ID,
			RelationType:    r.RelationType,
			FromEntityID:    r.FromEntityID,
			ToEntityID:      r.ToEntityID,
			ConfidenceScore: r.ConfidenceScore,
			SourceText:      r.SourceText,
			ChunkID:         r.ChunkID,
		})
	}

	response.JSON(w, http.StatusOK, dto.AnalysisResponse{
		DocumentID:        docID,
		JobID:             analysis.JobID,
		Status:            "completed",
		Summary:           analysis.Summary,
		Entities:          entities,
		Relationships:     rels,
		EntityCount:       analysis.EntityCount,
		RelationshipCount: analysis.RelationshipCount,
		EvidenceCount:     analysis.EvidenceCount,
		ConfidenceScore:   analysis.ConfidenceScore,
		ModelProvider:     analysis.ModelProvider,
		PromptVersion:     analysis.PromptVersion,
		TokensUsed:        analysis.TokensUsed,
		ProcessingMs:      analysis.ProcessingMs,
	}, nil)
}
