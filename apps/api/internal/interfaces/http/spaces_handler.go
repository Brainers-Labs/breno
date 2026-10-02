package http

import (
	"encoding/json"
	"net/http"
	"strings"

	"company-brain/api/internal/application/spaces"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
)

// SpacesHandler exposes ADR-010 knowledge spaces and per-object sharing.
type SpacesHandler struct {
	svc *spaces.Service
}

func NewSpacesHandler(svc *spaces.Service) *SpacesHandler {
	return &SpacesHandler{svc: svc}
}

// isOrgAdmin reports whether the authenticated identity carries an org-admin
// role; org admins bypass space-owner checks (they administer the org).
func isOrgAdmin(r *http.Request) bool {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		return false
	}
	if reqCtx.Identity.IsSuperAdmin {
		return true
	}
	for _, role := range reqCtx.Identity.Roles {
		switch strings.ToLower(role.Name) {
		case "admin", "super admin", "super_admin", "org admin", "owner":
			return true
		}
	}
	return false
}

// CreateSpace — POST /api/v1/spaces
func (h *SpacesHandler) CreateSpace(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	var req struct {
		Slug        string `json:"slug"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Visibility  string `json:"visibility"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "invalid request body", nil)
		return
	}
	sp, err := h.svc.CreateSpace(r.Context(), orgID, req.Slug, req.Name, req.Description, req.Visibility, userIDFromRequest(r))
	if err != nil {
		response.Error(w, http.StatusConflict, "SPACE_CREATE_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusCreated, sp, nil)
}

// ListSpaces — GET /api/v1/spaces
func (h *SpacesHandler) ListSpaces(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	out, err := h.svc.ListSpaces(r.Context(), orgID, userIDFromRequest(r))
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"count": len(out), "spaces": out}, nil)
}

// AddMember — POST /api/v1/spaces/{id}/members
func (h *SpacesHandler) AddMember(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	var req struct {
		UserID string `json:"user_id"`
		Role   string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.UserID == "" {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "user_id required", nil)
		return
	}
	if req.Role == "" {
		req.Role = "viewer"
	}
	if err := h.svc.AddMember(r.Context(), orgID, chi.URLParam(r, "id"), req.UserID, req.Role, userIDFromRequest(r), isOrgAdmin(r)); err != nil {
		response.Error(w, http.StatusForbidden, "SPACE_MEMBER_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"space_id": chi.URLParam(r, "id"), "user_id": req.UserID, "role": req.Role}, nil)
}

// RemoveMember — DELETE /api/v1/spaces/{id}/members/{user_id}
func (h *SpacesHandler) RemoveMember(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	if err := h.svc.RemoveMember(r.Context(), orgID, chi.URLParam(r, "id"), chi.URLParam(r, "user_id"), userIDFromRequest(r), isOrgAdmin(r)); err != nil {
		response.Error(w, http.StatusForbidden, "SPACE_MEMBER_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"removed": chi.URLParam(r, "user_id")}, nil)
}

// ListMembers — GET /api/v1/spaces/{id}/members
func (h *SpacesHandler) ListMembers(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	out, err := h.svc.ListMembers(r.Context(), orgID, chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"count": len(out), "members": out}, nil)
}

// AssignDocument — PUT /api/v1/documents/{id}/space
func (h *SpacesHandler) AssignDocument(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	var req struct {
		SpaceID string `json:"space_id"` // empty = back to the org commons
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "invalid request body", nil)
		return
	}
	if err := h.svc.AssignDocument(r.Context(), orgID, chi.URLParam(r, "id"), req.SpaceID, userIDFromRequest(r), isOrgAdmin(r)); err != nil {
		response.Error(w, http.StatusForbidden, "SPACE_ASSIGN_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"document_id": chi.URLParam(r, "id"), "space_id": req.SpaceID}, nil)
}

// ShareDocument — POST /api/v1/documents/{id}/shares
func (h *SpacesHandler) ShareDocument(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	var req struct {
		UserID string `json:"user_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.UserID == "" {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "user_id required", nil)
		return
	}
	actor := userIDFromRequest(r)
	docID := chi.URLParam(r, "id")
	// Only someone who can read the document may share it (6.4: sharing is a
	// capability of access, not a backdoor around it).
	if !isOrgAdmin(r) {
		readable, err := h.svc.CanRead(r.Context(), orgID, docID, actor)
		if err != nil || !readable {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
			return
		}
	}
	sh, err := h.svc.ShareDocument(r.Context(), orgID, docID, req.UserID, actor)
	if err != nil {
		response.Error(w, http.StatusConflict, "SHARE_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusCreated, sh, nil)
}

// ListShares — GET /api/v1/documents/{id}/shares
func (h *SpacesHandler) ListShares(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	out, err := h.svc.ListShares(r.Context(), orgID, chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"count": len(out), "shares": out}, nil)
}

// RevokeShare — DELETE /api/v1/documents/{id}/shares/{share_id}
func (h *SpacesHandler) RevokeShare(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	if err := h.svc.RevokeShare(r.Context(), orgID, chi.URLParam(r, "share_id")); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"revoked": chi.URLParam(r, "share_id")}, nil)
}
