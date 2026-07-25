package http

import (
	"encoding/json"
	"errors"
	"net/http"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/shared/response"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type MCPTokenHandler struct {
	svc *platform.MCPTokenService
}

func NewMCPTokenHandler(svc *platform.MCPTokenService) *MCPTokenHandler {
	return &MCPTokenHandler{svc: svc}
}

type createMCPTokenRequest struct {
	Name    string   `json:"name"`
	Scopes  []string `json:"scopes"`
	TTLDays int      `json:"ttl_days"`
}

// CreateToken mints an external MCP access token for the caller's current org.
// The raw token appears in this response ONLY — it is never retrievable again.
func (h *MCPTokenHandler) CreateToken(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var req createMCPTokenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid token payload", nil)
		return
	}
	tok, err := h.svc.CreateToken(r.Context(), id.OrganizationID, id.UserID, req.Name, req.Scopes, req.TTLDays)
	if err != nil {
		if errors.Is(err, platform.ErrMCPTokenBadRequest) {
			response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "TOKEN_CREATE_FAILED", "could not create token", nil)
		return
	}
	response.JSON(w, http.StatusCreated, tok, nil)
}

// ListTokens returns the caller's tokens for their current org (redacted).
func (h *MCPTokenHandler) ListTokens(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	toks, err := h.svc.ListTokens(r.Context(), id.OrganizationID, id.UserID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not list tokens", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"tokens": toks}, nil)
}

// RevokeToken kills one of the caller's tokens immediately.
func (h *MCPTokenHandler) RevokeToken(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	tokenID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid token id", nil)
		return
	}
	if err := h.svc.RevokeToken(r.Context(), id.OrganizationID, id.UserID, tokenID); err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "token not found", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]bool{"revoked": true}, nil)
}

// AdminListTokens returns ALL active tokens for the caller's org (admin-level).
func (h *MCPTokenHandler) AdminListTokens(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	toks, err := h.svc.AdminListTokensWithOwner(r.Context(), id.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not list tokens", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"tokens": toks}, nil)
}

// AdminRevokeToken revokes any token in the org (admin override).
func (h *MCPTokenHandler) AdminRevokeToken(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	tokenID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid token id", nil)
		return
	}
	if err := h.svc.AdminRevokeToken(r.Context(), id.OrganizationID, tokenID); err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "token not found", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]bool{"revoked": true}, nil)
}
