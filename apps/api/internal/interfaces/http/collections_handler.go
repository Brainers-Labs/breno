package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"company-brain/api/internal/application/collections"
	"company-brain/api/internal/application/spaces"
	"company-brain/api/internal/shared/response"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CollectionsHandler exposes user-curated groups of library items (PE audit
// item 1b) — distinct from ADR-010 spaces, which are org-admin-gated.
// collectionsService is the slice of collections.Service the HTTP layer needs.
// Keeping it narrow lets the handler be tested without a database.
type collectionsService interface {
	Create(ctx context.Context, orgID, userID, name string) (*collections.Collection, error)
	List(ctx context.Context, orgID, userID string) ([]*collections.Collection, error)
	Rename(ctx context.Context, orgID, userID, collectionID, name string) error
	Delete(ctx context.Context, orgID, userID, collectionID string) error
	AddDocument(ctx context.Context, orgID, userID, collectionID, docID string) error
	RemoveDocument(ctx context.Context, orgID, userID, collectionID, docID string) error
	ListDocumentIDs(ctx context.Context, orgID, userID, collectionID string) ([]string, error)
}

type CollectionsHandler struct {
	svc    collectionsService
	spaces *spaces.Service // optional — only readable items may be filed
}

// SetSpaces makes AddDocument refuse items the caller can't read (ADR-010).
func (h *CollectionsHandler) SetSpaces(s *spaces.Service) { h.spaces = s }

func NewCollectionsHandler(svc collectionsService) *CollectionsHandler {
	return &CollectionsHandler{svc: svc}
}

// CreateCollection — POST /api/v1/collections {name}
func (h *CollectionsHandler) CreateCollection(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "unable to parse request JSON", nil)
		return
	}
	c, err := h.svc.Create(r.Context(), orgID, userIDFromRequest(r), req.Name)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusCreated, c, nil)
}

// ListCollections — GET /api/v1/collections
func (h *CollectionsHandler) ListCollections(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	list, err := h.svc.List(r.Context(), orgID, userIDFromRequest(r))
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not load collections", nil)
		return
	}
	response.JSON(w, http.StatusOK, list, nil)
}

// RenameCollection — PATCH /api/v1/collections/{id} {name}
func (h *CollectionsHandler) RenameCollection(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	id := chi.URLParam(r, "id")
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "unable to parse request JSON", nil)
		return
	}
	if err := h.svc.Rename(r.Context(), orgID, userIDFromRequest(r), id, req.Name); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "collection not found", nil)
			return
		}
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"id": id}, nil)
}

// DeleteCollection — DELETE /api/v1/collections/{id}
func (h *CollectionsHandler) DeleteCollection(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	id := chi.URLParam(r, "id")
	if err := h.svc.Delete(r.Context(), orgID, userIDFromRequest(r), id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "collection not found", nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not delete collection", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"id": id}, nil)
}

// AddDocument — POST /api/v1/collections/{id}/documents {doc_id}
func (h *CollectionsHandler) AddDocument(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	id := chi.URLParam(r, "id")
	var req struct {
		DocID string `json:"doc_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.DocID == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "doc_id is required", nil)
		return
	}
	if h.spaces != nil {
		if _, perr := uuid.Parse(req.DocID); perr != nil {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
			return
		}
		if readable, rerr := h.spaces.CanRead(r.Context(), orgID, req.DocID, userIDFromRequest(r)); rerr != nil || !readable {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
			return
		}
	}
	if err := h.svc.AddDocument(r.Context(), orgID, userIDFromRequest(r), id, req.DocID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "collection not found", nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not add document", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"doc_id": req.DocID}, nil)
}

// RemoveDocument — DELETE /api/v1/collections/{id}/documents/{doc_id}
func (h *CollectionsHandler) RemoveDocument(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	id := chi.URLParam(r, "id")
	docID := chi.URLParam(r, "doc_id")
	if err := h.svc.RemoveDocument(r.Context(), orgID, userIDFromRequest(r), id, docID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "collection not found", nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not remove document", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"doc_id": docID}, nil)
}

// ListDocuments — GET /api/v1/collections/{id}/documents
func (h *CollectionsHandler) ListDocuments(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	id := chi.URLParam(r, "id")
	ids, err := h.svc.ListDocumentIDs(r.Context(), orgID, userIDFromRequest(r), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "collection not found", nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not load documents", nil)
		return
	}
	response.JSON(w, http.StatusOK, ids, nil)
}
