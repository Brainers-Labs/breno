package http

import (
	"context"
	"log/slog"
	"net/http"

	"company-brain/api/internal/application/dto"
	"company-brain/api/internal/application/services"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/shared/response"
	"github.com/go-chi/chi/v5"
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
	log          *slog.Logger
}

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

// TriggerProcessing handles POST /api/v1/processing/run/{documentId}
// Manually triggers AI processing for a specific document.
func (h *ProcessingHandler) TriggerProcessing(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	docID := chi.URLParam(r, "documentId")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	job, err := h.jobRepo.GetByDocumentID(ctx, docID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "no processing job found for document", nil)
		return
	}
	// The repository call above isn't org-scoped by itself — this job row
	// carries its own OrgID, so a mismatch here means the document belongs
	// to another tenant. 404, not 403: existence is not leaked (matches
	// DocumentHandler.GetDocument's convention).
	if job.OrgID != orgID {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "no processing job found for document", nil)
		return
	}
	if job.Status != "queued" && job.Status != "failed" {
		response.JSON(w, http.StatusOK, dto.TriggerProcessingResponse{
			JobID:      job.ID,
			DocumentID: docID,
			Status:     job.Status,
			Message:    "job is already " + job.Status,
		}, nil)
		return
	}

	// Reset to queued so the pipeline will accept it
	if job.Status == "failed" {
		if err := h.jobRepo.UpdateStatus(ctx, job.ID, "queued", ""); err != nil {
			response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to reset job", nil)
			return
		}
	}

	// Trigger processing asynchronously. Detach from the request lifetime
	// (context.WithoutCancel) so the pipeline is not cancelled the moment we
	// return 202; the org context is preserved for RLS, and ProcessJob also
	// re-derives the tenant from the job itself.
	bgCtx := context.WithoutCancel(r.Context())
	go func() {
		if err := h.pipeline.ProcessJob(bgCtx, job.ID); err != nil {
			h.log.Error("manual trigger: processing failed", "job_id", job.ID, "error", err)
		}
	}()

	response.JSON(w, http.StatusAccepted, dto.TriggerProcessingResponse{
		JobID:      job.ID,
		DocumentID: docID,
		Status:     "processing",
		Message:    "AI processing pipeline started",
	}, nil)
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
