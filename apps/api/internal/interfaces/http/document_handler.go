package http

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"company-brain/api/internal/application/dto"
	"company-brain/api/internal/application/services"
	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/application/spaces"
	"company-brain/api/internal/domain/entities"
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
	analysisRepo repositories.AIAnalysisResultRepository // optional — card summaries
	evidenceRepo repositories.EvidenceRepository          // optional — the Reader tab's full text
	spaces       *spaces.Service                          // optional — ADR-010 space visibility on reads
	meterSvc     *metering.Service
	log          *slog.Logger
}

// SetSpaces enables ADR-010 space-visibility enforcement on document reads.
func (h *DocumentHandler) SetSpaces(s *spaces.Service) { h.spaces = s }

// SetAnalysisRepo supplies the summaries a card shows. Without it cards still
// render, just without their brief.
func (h *DocumentHandler) SetAnalysisRepo(r repositories.AIAnalysisResultRepository) {
	h.analysisRepo = r
}

// SetEvidenceRepo supplies the extracted text the Reader tab renders.
func (h *DocumentHandler) SetEvidenceRepo(r repositories.EvidenceRepository) {
	h.evidenceRepo = r
}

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
		Tags:        doc.Tags,
	}
	if doc.SourceURL != nil {
		resp.SourceURL = *doc.SourceURL
	}
	if doc.ThumbnailURL != nil {
		resp.ThumbnailURL = *doc.ThumbnailURL
	}
	response.JSON(w, http.StatusOK, resp, nil)
}

// GetText handles GET /api/v1/documents/{id}/text — the Reader tab's full
// extracted text, as opposed to the Notebook tab's AI-written summary.
func (h *DocumentHandler) GetText(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	// Confirms org ownership before any evidence is read — evidence rows
	// aren't themselves org-scoped, the document they belong to is.
	if _, err := h.docRepo.GetByIDForOrg(ctx, id, orgID); err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
		return
	}

	if h.evidenceRepo == nil {
		response.JSON(w, http.StatusOK, map[string]interface{}{"document_id": id, "text": ""}, nil)
		return
	}

	evidence, err := h.evidenceRepo.ListByDocument(ctx, id)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load document text", nil)
		return
	}

	var sb strings.Builder
	for i, e := range evidence {
		if i > 0 {
			sb.WriteString("\n\n")
		}
		sb.WriteString(e.ExtractedText)
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{"document_id": id, "text": sb.String()}, nil)
}

// UpdateTags handles PATCH /api/v1/documents/{id}/tags.
func (h *DocumentHandler) UpdateTags(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	var req struct {
		Tags []string `json:"tags"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "unable to parse request JSON", nil)
		return
	}

	if err := h.docRepo.UpdateTags(ctx, id, orgID, req.Tags); err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
		return
	}

	if req.Tags == nil {
		req.Tags = []string{}
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"id": id, "tags": req.Tags}, nil)
}

// readableDocs drops documents the requester may not read (ADR-010). Pages can
// come back short — correctness over cosmetic pagination.
//
// Every listing route goes through here rather than repeating the filter: a
// second copy is how one of them eventually forgets to filter at all.
func (h *DocumentHandler) readableDocs(ctx context.Context, r *http.Request, orgID string, docs []*entities.Document) ([]*entities.Document, error) {
	if h.spaces == nil || len(docs) == 0 {
		return docs, nil
	}
	ids := make([]string, 0, len(docs))
	for _, d := range docs {
		ids = append(ids, d.ID)
	}
	readable, err := h.spaces.FilterReadable(ctx, orgID, userIDFromRequest(r), ids)
	if err != nil {
		return nil, err
	}
	visible := docs[:0]
	for _, d := range docs {
		if readable[d.ID] {
			visible = append(visible, d)
		}
	}
	return visible, nil
}

// CardResponse is one card on the personal home: the saved thing, as something
// to look at rather than a row in a file table.
type CardResponse struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Status       string    `json:"status"`
	Summary      string    `json:"summary,omitempty"`
	SourceURL    string    `json:"source_url,omitempty"`
	ThumbnailURL string    `json:"thumbnail_url,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	Tags         []string  `json:"tags"`
}

// ListCards handles GET /api/v1/documents/cards.
//
// It is the documents list plus the one thing a card cannot be drawn without:
// its summary. Summaries are fetched for the whole page in one query, because a
// card list asking per card would issue a query per tile.
func (h *DocumentHandler) ListCards(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	page := pagination.Parse(r)
	docs, err := h.docRepo.ListByOrgPage(ctx, orgID, page.Limit, page.Offset)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list cards", nil)
		return
	}

	docs, err = h.readableDocs(ctx, r, orgID, docs)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to apply space visibility", nil)
		return
	}

	summaries := map[string]string{}
	if h.analysisRepo != nil && len(docs) > 0 {
		ids := make([]string, 0, len(docs))
		for _, d := range docs {
			ids = append(ids, d.ID)
		}
		// A card without its summary is still a card; failing the page would
		// be worse than showing it thin.
		if found, serr := h.analysisRepo.SummariesForDocs(ctx, ids); serr == nil {
			summaries = found
		} else {
			h.log.Warn("could not load card summaries", "error", serr)
		}
	}

	cards := make([]CardResponse, 0, len(docs))
	for _, d := range docs {
		tags := d.Tags
		if tags == nil {
			tags = []string{}
		}
		c := CardResponse{
			ID:        d.ID,
			Title:     d.Title,
			Status:    d.Status,
			Summary:   summaries[d.ID],
			CreatedAt: d.CreatedAt,
			Tags:      tags,
		}
		if d.SourceURL != nil {
			c.SourceURL = *d.SourceURL
		}
		if d.ThumbnailURL != nil {
			c.ThumbnailURL = *d.ThumbnailURL
		}
		cards = append(cards, c)
	}
	response.JSON(w, http.StatusOK, cards, page.NewMeta(len(cards)))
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

	docs, err = h.readableDocs(ctx, r, orgID, docs)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to apply space visibility", nil)
		return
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
