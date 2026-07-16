package http

import (
	"io"
	"log/slog"
	"net/http"

	"company-brain/api/internal/application/dto"
	"company-brain/api/internal/application/services"
	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/application/spaces"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/metering"
	"company-brain/api/internal/shared/pagination"
	"company-brain/api/internal/shared/response"
	"github.com/go-chi/chi/v5"
)

const maxUploadMemory = 10 << 20 // 10 MB

type DocumentHandler struct {
	ingestionSvc *services.DocumentIngestionService
	docRepo      repositories.DocumentRepository
	jobRepo      repositories.ProcessingJobRepository
	spaces       *spaces.Service // optional — ADR-010 space visibility on reads
	meterSvc     *metering.Service
	log          *slog.Logger
}

// SetSpaces enables ADR-010 space-visibility enforcement on document reads.
func (h *DocumentHandler) SetSpaces(s *spaces.Service) { h.spaces = s }

func NewDocumentHandler(
	ingestionSvc *services.DocumentIngestionService,
	docRepo repositories.DocumentRepository,
	jobRepo repositories.ProcessingJobRepository,
	meterSvc *metering.Service,
	log *slog.Logger,
) *DocumentHandler {
	return &DocumentHandler{
		ingestionSvc: ingestionSvc,
		docRepo:      docRepo,
		jobRepo:      jobRepo,
		meterSvc:     meterSvc,
		log:          log,
	}
}

// Upload handles POST /api/v1/documents/upload
func (h *DocumentHandler) Upload(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	if err := r.ParseMultipartForm(maxUploadMemory); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_FORM", "invalid multipart form data", nil)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "MISSING_FILE", "missing 'file' field in form data", nil)
		return
	}
	defer file.Close()

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	if allowed, _, err := h.meterSvc.CheckCap(ctx, orgID, "upload"); err != nil {
		h.log.Error("failed to check upload cap", "error", err, "org_id", orgID)
	} else if !allowed {
		response.Error(w, http.StatusTooManyRequests, "PLAN_LIMIT", "You have reached the upload limit for your Free plan. Please upgrade to Pro for unlimited uploads.", nil)
		return
	}

	uploadSource := sources.NewUploadSource(
		orgID,
		header.Filename,
		header.Header.Get("Content-Type"),
		header.Size,
		io.Reader(file),
	)

	result, err := h.ingestionSvc.Ingest(ctx, uploadSource)
	if err != nil {
		h.log.Error("ingestion failed", "error", err, "filename", header.Filename)
		response.Error(w, http.StatusBadRequest, "INGESTION_FAILED", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusCreated, result, nil)
}

// GetDocument handles GET /api/v1/documents/{id}
func (h *DocumentHandler) GetDocument(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	doc, err := h.docRepo.GetByIDForOrg(ctx, id, orgID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
		return
	}

	// ADR-010: restricted-space documents 404 for non-members — existence is
	// not leaked.
	if h.spaces != nil {
		if readable, serr := h.spaces.CanRead(ctx, orgID, id, userIDFromRequest(r)); serr != nil || !readable {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
			return
		}
	}

	resp := dto.DocumentResponse{
		ID:          doc.ID,
		OrgID:       doc.OrgID,
		Title:       doc.Title,
		Status:      doc.Status,
		ContentHash: doc.ContentHash,
		CreatedAt:   doc.CreatedAt,
		UpdatedAt:   doc.UpdatedAt,
	}
	response.JSON(w, http.StatusOK, resp, nil)
}

// ListDocuments handles GET /api/v1/documents
func (h *DocumentHandler) ListDocuments(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	page := pagination.Parse(r)
	docs, err := h.docRepo.ListByOrgPage(ctx, orgID, page.Limit, page.Offset)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list documents", nil)
		return
	}

	// ADR-010: drop documents the requester may not read. Pages can come back
	// short — correctness over cosmetic pagination.
	if h.spaces != nil && len(docs) > 0 {
		ids := make([]string, 0, len(docs))
		for _, d := range docs {
			ids = append(ids, d.ID)
		}
		readable, serr := h.spaces.FilterReadable(ctx, orgID, userIDFromRequest(r), ids)
		if serr != nil {
			response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to apply space visibility", nil)
			return
		}
		visible := docs[:0]
		for _, d := range docs {
			if readable[d.ID] {
				visible = append(visible, d)
			}
		}
		docs = visible
	}

	results := make([]dto.DocumentResponse, 0, len(docs))
	for _, doc := range docs {
		results = append(results, dto.DocumentResponse{
			ID:          doc.ID,
			OrgID:       doc.OrgID,
			Title:       doc.Title,
			Status:      doc.Status,
			ContentHash: doc.ContentHash,
			CreatedAt:   doc.CreatedAt,
			UpdatedAt:   doc.UpdatedAt,
		})
	}
	response.JSON(w, http.StatusOK, results, page.NewMeta(len(results)))
}

// DeleteDocument handles DELETE /api/v1/documents/{id}
func (h *DocumentHandler) DeleteDocument(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	// Ownership check before mutation — Delete itself is not org-scoped.
	if _, err := h.docRepo.GetByIDForOrg(ctx, id, orgID); err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found or already deleted", nil)
		return
	}

	if err := h.docRepo.Delete(ctx, id); err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found or already deleted", nil)
		return
	}

	response.JSON(w, http.StatusOK, dto.DeleteResponse{Message: "Document deleted successfully"}, nil)
}

// GetDocumentStatus handles GET /api/v1/documents/{id}/status
func (h *DocumentHandler) GetDocumentStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	doc, err := h.docRepo.GetByIDForOrg(ctx, id, orgID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
		return
	}

	statusResp := dto.StatusResponse{
		DocumentID: doc.ID,
		Status:     doc.Status,
	}

	// Optionally attach the associated job ID if one exists
	job, jobErr := h.jobRepo.GetByDocumentID(ctx, id)
	if jobErr == nil && job != nil {
		statusResp.JobID = job.ID
		statusResp.LastError = job.ErrorMessage
	}

	response.JSON(w, http.StatusOK, statusResp, nil)
}
