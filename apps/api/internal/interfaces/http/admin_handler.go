package http

import (
	"encoding/json"
	"net/http"
	"strconv"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type AdminHandler struct {
	userSvc     *platform.UserService
	providerSvc *platform.ProviderService
	settingsSvc *platform.SettingsService
	auditSvc    *platform.AuditService
}

func NewAdminHandler(
	userSvc *platform.UserService,
	providerSvc *platform.ProviderService,
	settingsSvc *platform.SettingsService,
	auditSvc *platform.AuditService,
) *AdminHandler {
	return &AdminHandler{
		userSvc:     userSvc,
		providerSvc: providerSvc,
		settingsSvc: settingsSvc,
		auditSvc:    auditSvc,
	}
}

// GetMe returns the authenticated user's own profile. Available to any
// authenticated user (no admin permission required).
func (h *AdminHandler) GetMe(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}
	user, err := h.userSvc.GetUser(r.Context(), reqCtx.Identity.UserID, reqCtx.Identity.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "user profile not found", nil)
		return
	}
	response.JSON(w, http.StatusOK, user, nil)
}

// UpdateMe lets the authenticated user edit their own display name.
func (h *AdminHandler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid payload", nil)
		return
	}
	user, err := h.userSvc.UpdateProfile(r.Context(), reqCtx.Identity.UserID, reqCtx.Identity.OrganizationID, body.Name)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not update profile", nil)
		return
	}
	response.JSON(w, http.StatusOK, user, nil)
}

func (h *AdminHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}

	users, err := h.userSvc.ListUsers(r.Context(), reqCtx.Identity.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, users, nil)
}

type InviteUserRequest struct {
	Email string `json:"email"`
	Name  string `json:"name"`
	Role  string `json:"role"`
}

func (h *AdminHandler) InviteUser(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}

	var req InviteUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request payload", nil)
		return
	}

	user, err := h.userSvc.InviteUser(r.Context(), req.Email, req.Name, req.Role, reqCtx.Identity.OrganizationID, reqCtx.Identity.UserID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	h.auditSvc.Log(r.Context(), "user:invite", "user", user.ID.String(), nil, map[string]interface{}{"email": req.Email, "role": req.Role}, "success", 0, r)

	response.JSON(w, http.StatusOK, user, nil)
}

type UpdateUserRoleRequest struct {
	Role string `json:"role"`
}

func (h *AdminHandler) UpdateUserRole(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}

	targetIDStr := chi.URLParam(r, "id")
	targetID, err := uuid.Parse(targetIDStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid target user id", nil)
		return
	}

	var req UpdateUserRoleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request payload", nil)
		return
	}

	err = h.userSvc.UpdateRole(r.Context(), targetID, reqCtx.Identity.OrganizationID, req.Role)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	h.auditSvc.Log(r.Context(), "user:update_role", "user", targetIDStr, nil, map[string]interface{}{"role": req.Role}, "success", 0, r)

	response.JSON(w, http.StatusOK, map[string]bool{"success": true}, nil)
}

func (h *AdminHandler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}

	targetIDStr := chi.URLParam(r, "id")
	targetID, err := uuid.Parse(targetIDStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid target user id", nil)
		return
	}

	err = h.userSvc.DeleteUser(r.Context(), targetID, reqCtx.Identity.OrganizationID, reqCtx.Identity.UserID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	h.auditSvc.Log(r.Context(), "user:delete", "user", targetIDStr, nil, nil, "success", 0, r)

	response.JSON(w, http.StatusOK, map[string]bool{"success": true}, nil)
}

func (h *AdminHandler) ListProviders(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}

	providers, err := h.providerSvc.ListProviders(r.Context(), reqCtx.Identity.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, providers, nil)
}

func (h *AdminHandler) UpdateProvider(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}

	var req platform.ProviderDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request payload", nil)
		return
	}

	err := h.providerSvc.UpdateProvider(r.Context(), reqCtx.Identity.OrganizationID, &req)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	h.auditSvc.Log(r.Context(), "provider:update", "provider", req.ProviderName, nil, map[string]interface{}{"enabled": req.Enabled, "model": req.ModelName}, "success", 0, r)

	response.JSON(w, http.StatusOK, map[string]bool{"success": true}, nil)
}

func (h *AdminHandler) GetSettings(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}

	settings, err := h.settingsSvc.GetMergedSettings(r.Context(), reqCtx.Identity.OrganizationID, reqCtx.Identity.UserID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, settings, nil)
}

func (h *AdminHandler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}

	var req map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid settings payload", nil)
		return
	}

	err := h.settingsSvc.UpdateOrgSettings(r.Context(), reqCtx.Identity.OrganizationID, req)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	h.auditSvc.Log(r.Context(), "settings:update", "settings", reqCtx.Identity.OrganizationID.String(), nil, req, "success", 0, r)

	response.JSON(w, http.StatusOK, map[string]bool{"success": true}, nil)
}

func (h *AdminHandler) ListAuditLogs(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}

	limitStr := r.URL.Query().Get("limit")
	limit := 50
	if val, err := strconv.Atoi(limitStr); err == nil && val > 0 {
		limit = val
	}

	logs, err := h.auditSvc.ListLogs(r.Context(), reqCtx.Identity.OrganizationID, limit)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, logs, nil)
}
