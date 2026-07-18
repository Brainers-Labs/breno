package http

import (
	"encoding/json"
	"errors"
	"net/http"

	"company-brain/api/internal/application/portability"
	"company-brain/api/internal/shared/response"
)

type PortabilityHandler struct {
	svc *portability.Service
}

func NewPortabilityHandler(svc *portability.Service) *PortabilityHandler {
	return &PortabilityHandler{svc: svc}
}

type exportRequest struct {
	DocIDs []string `json:"doc_ids"`
}

// Export returns a portable bundle of the caller's org knowledge. An empty
// doc_ids exports the whole org; otherwise just the listed documents.
func (h *PortabilityHandler) Export(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var req exportRequest
	_ = json.NewDecoder(r.Body).Decode(&req) // body optional
	bundle, err := h.svc.Export(r.Context(), id.OrganizationID.String(), req.DocIDs)
	if err != nil {
		if errors.Is(err, portability.ErrNothingToExport) {
			response.Error(w, http.StatusNotFound, "NOTHING_TO_EXPORT", "no documents to export", nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "EXPORT_FAILED", "could not export knowledge", nil)
		return
	}
	response.JSON(w, http.StatusOK, bundle, nil)
}

// Import re-ingests a bundle into the caller's current org.
func (h *PortabilityHandler) Import(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var bundle portability.Bundle
	if err := json.NewDecoder(r.Body).Decode(&bundle); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid bundle payload", nil)
		return
	}
	results, err := h.svc.Import(r.Context(), id.OrganizationID.String(), &bundle)
	if err != nil && !errors.Is(err, portability.ErrEmptyBundle) {
		response.Error(w, http.StatusInternalServerError, "IMPORT_FAILED", "could not import knowledge", nil)
		return
	}
	if errors.Is(err, portability.ErrEmptyBundle) {
		response.Error(w, http.StatusBadRequest, "EMPTY_BUNDLE", "bundle contains no importable documents", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"results": results}, nil)
}

type shareRequest struct {
	DocIDs      []string `json:"doc_ids"`
	TargetOrgID string   `json:"target_org_id"`
}

// Share copies selected documents from the caller's current org into another org
// they belong to.
func (h *PortabilityHandler) Share(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var req shareRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid share payload", nil)
		return
	}
	if req.TargetOrgID == "" || len(req.DocIDs) == 0 {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "target_org_id and at least one document are required", nil)
		return
	}
	results, err := h.svc.ShareToOrg(r.Context(), id.OrganizationID.String(), req.TargetOrgID, id.UserID, req.DocIDs)
	if err != nil {
		switch {
		case errors.Is(err, portability.ErrNotAMemberOfTarget):
			response.Error(w, http.StatusForbidden, "FORBIDDEN", err.Error(), nil)
		case errors.Is(err, portability.ErrNothingToExport):
			response.Error(w, http.StatusNotFound, "NOTHING_TO_SHARE", "no matching documents to share", nil)
		case errors.Is(err, portability.ErrEmptyBundle):
			response.Error(w, http.StatusBadRequest, "EMPTY_BUNDLE", "the selected documents have no content to share", nil)
		default:
			response.Error(w, http.StatusInternalServerError, "SHARE_FAILED", "could not share knowledge", nil)
		}
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"results": results}, nil)
}
