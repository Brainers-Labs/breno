package http

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// AICredentialManager applies AI-provider credentials saved in Settings to the
// live generation + embedding providers (so a new key works without a restart)
// and validates a candidate key with a real call. Implemented in bootstrap,
// where the concrete providers are held, to keep this package decoupled.
type AICredentialManager interface {
	Apply(apiKey, baseURL, model string)
	Test(ctx context.Context, apiKey, baseURL string) error
	// InvalidateResolver clears the per-agent provider cache after a registry or
	// binding change, so new keys/endpoints take effect immediately.
	InvalidateResolver()
}

// adminUserService is the slice of platform.UserService the admin HTTP layer
// needs. Narrowing it keeps the handler testable without a user database.
type adminUserService interface {
	GetUser(ctx context.Context, userID, orgID uuid.UUID) (*platform.UserDTO, error)
	UpdateProfile(ctx context.Context, userID, orgID uuid.UUID, name string) (*platform.UserDTO, error)
	CompleteOnboarding(ctx context.Context, userID uuid.UUID) error
	CompleteCardTour(ctx context.Context, userID uuid.UUID) error
	ListUsers(ctx context.Context, orgID uuid.UUID) ([]*platform.UserDTO, error)
	InviteUser(ctx context.Context, email, name, role string, orgID, actorID uuid.UUID) (*platform.UserDTO, error)
	UpdateRole(ctx context.Context, userID, orgID uuid.UUID, role string) error
	DeleteUser(ctx context.Context, userID, orgID, actorID uuid.UUID) error
	CheckRoleChange(ctx context.Context, orgID, actorID, targetID uuid.UUID, newRole string) error
	TransferOwnership(ctx context.Context, orgID, actorID, newOwnerID uuid.UUID) error
}

type AdminHandler struct {
	userSvc     adminUserService
	providerSvc *platform.ProviderService
	settingsSvc *platform.SettingsService
	auditSvc    *platform.AuditService
	aiManager   AICredentialManager
}

// SetAIManager wires the runtime AI credential manager (called from bootstrap
// after construction so the constructor signature stays stable).
func (h *AdminHandler) SetAIManager(m AICredentialManager) { h.aiManager = m }

func NewAdminHandler(
	userSvc adminUserService,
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

// CompleteOnboarding marks the caller's own post-registration tour as seen.
// Available to any authenticated user, same as GetMe/UpdateMe.
func (h *AdminHandler) CompleteOnboarding(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}
	if err := h.userSvc.CompleteOnboarding(r.Context(), reqCtx.Identity.UserID); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not update onboarding status", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]bool{"onboarding_completed": true}, nil)
}

// CompleteCardTour marks the caller's own library-item (card detail page)
// tour as seen — independent of CompleteOnboarding.
func (h *AdminHandler) CompleteCardTour(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}
	if err := h.userSvc.CompleteCardTour(r.Context(), reqCtx.Identity.UserID); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not update card tour status", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]bool{"card_tour_completed": true}, nil)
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
		writeMembershipError(w, err)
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

	if err := h.userSvc.CheckRoleChange(r.Context(), reqCtx.Identity.OrganizationID, reqCtx.Identity.UserID, targetID, req.Role); err != nil && !reqCtx.Identity.IsSuperAdmin {
		writeMembershipError(w, err)
		return
	}
	err = h.userSvc.UpdateRole(r.Context(), targetID, reqCtx.Identity.OrganizationID, req.Role)
	if err != nil {
		writeMembershipError(w, err)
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

	if err := h.userSvc.CheckRoleChange(r.Context(), reqCtx.Identity.OrganizationID, reqCtx.Identity.UserID, targetID, ""); err != nil && !reqCtx.Identity.IsSuperAdmin {
		writeMembershipError(w, err)
		return
	}
	err = h.userSvc.DeleteUser(r.Context(), targetID, reqCtx.Identity.OrganizationID, reqCtx.Identity.UserID)
	if err != nil {
		writeMembershipError(w, err)
		return
	}

	h.auditSvc.Log(r.Context(), "user:remove_member", "user", targetIDStr, nil, nil, "success", 0, r)

	response.JSON(w, http.StatusOK, map[string]bool{"success": true}, nil)
}

// TransferOwnership hands the workspace to another member. Owner only.
func (h *AdminHandler) TransferOwnership(w http.ResponseWriter, r *http.Request) {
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
	if err := h.userSvc.TransferOwnership(r.Context(), reqCtx.Identity.OrganizationID, reqCtx.Identity.UserID, targetID); err != nil {
		writeMembershipError(w, err)
		return
	}
	h.auditSvc.Log(r.Context(), "user:transfer_ownership", "user", targetIDStr, nil, nil, "success", 0, r)
	response.JSON(w, http.StatusOK, map[string]bool{"success": true}, nil)
}

func writeMembershipError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, platform.ErrInvalidRole):
		response.Error(w, http.StatusBadRequest, "INVALID_ROLE", err.Error(), nil)
	case errors.Is(err, platform.ErrOwnerImmutable):
		response.Error(w, http.StatusConflict, "OWNER_IMMUTABLE", err.Error(), nil)
	case errors.Is(err, platform.ErrOwnerOnly):
		response.Error(w, http.StatusForbidden, "OWNER_ONLY", err.Error(), nil)
	case errors.Is(err, platform.ErrRoleRank):
		response.Error(w, http.StatusForbidden, "ROLE_RANK", err.Error(), nil)
	case errors.Is(err, platform.ErrNotAMember):
		response.Error(w, http.StatusNotFound, "NOT_A_MEMBER", "that person isn't a member of this workspace", nil)
	default:
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
	}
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
	if h.aiManager != nil {
		h.aiManager.InvalidateResolver()
	}
	response.JSON(w, http.StatusOK, map[string]bool{"success": true}, nil)
}

// DeleteProvider soft-deletes a provider from the org registry.
func (h *AdminHandler) DeleteProvider(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}
	name := chi.URLParam(r, "name")
	if err := h.providerSvc.DeleteProvider(r.Context(), reqCtx.Identity.OrganizationID, name); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	h.auditSvc.Log(r.Context(), "provider:delete", "provider", name, nil, nil, "success", 0, r)
	if h.aiManager != nil {
		h.aiManager.InvalidateResolver()
	}
	response.JSON(w, http.StatusOK, map[string]bool{"success": true}, nil)
}

// TestProvider validates a provider's key (submitted, or the stored one) with a
// live call, so the user gets immediate pass/fail feedback.
func (h *AdminHandler) TestProvider(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}
	var req struct {
		ProviderName string `json:"provider_name"`
		APIKey       string `json:"api_key"`
		Endpoint     string `json:"endpoint"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid payload", nil)
		return
	}
	key, base := req.APIKey, req.Endpoint
	if key == "" && req.ProviderName != "" {
		e, _, k, err := h.providerSvc.ProviderKey(r.Context(), reqCtx.Identity.OrganizationID, req.ProviderName)
		if err == nil {
			key = k
			if base == "" {
				base = e
			}
		}
	}
	if key == "" {
		response.Error(w, http.StatusBadRequest, "NO_KEY", "no API key provided or stored to test", nil)
		return
	}
	if h.aiManager == nil {
		response.Error(w, http.StatusServiceUnavailable, "UNAVAILABLE", "AI manager not configured", nil)
		return
	}
	if err := h.aiManager.Test(r.Context(), key, base); err != nil {
		response.JSON(w, http.StatusOK, map[string]interface{}{"ok": false, "message": err.Error()}, nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"ok": true, "message": "Connection successful"}, nil)
}

// ListBindings returns the per-agent provider routing for the org.
func (h *AdminHandler) ListBindings(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}
	bindings, err := h.providerSvc.ListBindings(r.Context(), reqCtx.Identity.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, bindings, nil)
}

// SetBinding upserts (or clears) an agent → provider binding.
func (h *AdminHandler) SetBinding(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}
	var req platform.AgentBinding
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid payload", nil)
		return
	}
	if err := h.providerSvc.SetBinding(r.Context(), reqCtx.Identity.OrganizationID, &req); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	h.auditSvc.Log(r.Context(), "provider:bind", "agent", req.AgentName, nil, map[string]interface{}{"provider": req.ProviderName}, "success", 0, r)
	if h.aiManager != nil {
		h.aiManager.InvalidateResolver()
	}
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

	// Never leak the stored AI provider key. Replace it with a boolean marker.
	if ai, ok := settings["ai"].(map[string]interface{}); ok {
		if k, _ := ai["api_key"].(string); k != "" {
			ai["api_key_set"] = true
		}
		delete(ai, "api_key")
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

	// AI credentials are managed only through the dedicated /settings/ai
	// endpoint (secret handling + runtime apply). Drop any `ai` key here so a
	// generic save can never overwrite (and wipe) the stored provider key.
	delete(req, "ai")

	// Keep the canonical organizations.name column in sync with the profile
	// section, so the org name is editable and consistent everywhere.
	if profile, ok := req["profile"].(map[string]interface{}); ok {
		name, _ := profile["display_name"].(string)
		if name == "" {
			name, _ = profile["legal_name"].(string)
		}
		if name != "" {
			if err := h.settingsSvc.UpdateOrgName(r.Context(), reqCtx.Identity.OrganizationID, name); err != nil {
				response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
				return
			}
		}
	}

	if err := h.settingsSvc.UpdateOrgSettings(r.Context(), reqCtx.Identity.OrganizationID, req); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	h.auditSvc.Log(r.Context(), "settings:update", "settings", reqCtx.Identity.OrganizationID.String(), nil, req, "success", 0, r)

	response.JSON(w, http.StatusOK, map[string]bool{"success": true}, nil)
}

// ─── AI provider configuration (/settings/ai) ────────────────────────────────

// GetAIConfig returns the org's AI provider settings with the key redacted.
func (h *AdminHandler) GetAIConfig(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}
	settings, err := h.settingsSvc.GetOrgSettings(r.Context(), reqCtx.Identity.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	ai, _ := settings["ai"].(map[string]interface{})
	if ai == nil {
		ai = map[string]interface{}{}
	}
	keySet := false
	if k, _ := ai["api_key"].(string); k != "" {
		keySet = true
	}
	delete(ai, "api_key")
	ai["api_key_set"] = keySet
	response.JSON(w, http.StatusOK, ai, nil)
}

type aiConfigRequest struct {
	Provider       string  `json:"provider"`
	APIKey         string  `json:"api_key"`
	APIBase        string  `json:"api_base"`
	Model          string  `json:"model"`
	EmbeddingModel string  `json:"embedding_model"`
	TopK           int     `json:"top_k"`
	MinConfidence  float64 `json:"min_confidence"`
}

// UpdateAIConfig persists the AI provider config and applies it to the live
// providers so retrieval/ingestion use it immediately. An empty api_key keeps
// the previously-stored key (so saving other fields doesn't clear it).
func (h *AdminHandler) UpdateAIConfig(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}
	var req aiConfigRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid ai config payload", nil)
		return
	}

	settings, err := h.settingsSvc.GetOrgSettings(r.Context(), reqCtx.Identity.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	ai, _ := settings["ai"].(map[string]interface{})
	if ai == nil {
		ai = map[string]interface{}{}
	}

	// Preserve the existing key when the field is left blank.
	if req.APIKey != "" {
		ai["api_key"] = req.APIKey
	}
	ai["provider"] = req.Provider
	ai["api_base"] = req.APIBase
	ai["model"] = req.Model
	ai["embedding_model"] = req.EmbeddingModel
	ai["top_k"] = req.TopK
	ai["min_confidence"] = req.MinConfidence

	if err := h.settingsSvc.UpdateOrgSettings(r.Context(), reqCtx.Identity.OrganizationID, map[string]interface{}{"ai": ai}); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	// Apply to the live providers (key falls back to the stored one).
	effectiveKey := req.APIKey
	if effectiveKey == "" {
		effectiveKey, _ = ai["api_key"].(string)
	}
	if h.aiManager != nil {
		h.aiManager.Apply(effectiveKey, req.APIBase, req.Model)
	}

	h.auditSvc.Log(r.Context(), "settings:ai_update", "settings", reqCtx.Identity.OrganizationID.String(), nil, map[string]interface{}{"provider": req.Provider, "model": req.Model}, "success", 0, r)
	response.JSON(w, http.StatusOK, map[string]bool{"success": true}, nil)
}

// TestAIConnection validates a candidate key (or the stored one) with a real
// embedding call, so the user gets immediate pass/fail feedback.
func (h *AdminHandler) TestAIConnection(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}
	var req aiConfigRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid payload", nil)
		return
	}
	key, base := req.APIKey, req.APIBase
	if key == "" {
		settings, _ := h.settingsSvc.GetOrgSettings(r.Context(), reqCtx.Identity.OrganizationID)
		if ai, ok := settings["ai"].(map[string]interface{}); ok {
			key, _ = ai["api_key"].(string)
			if base == "" {
				base, _ = ai["api_base"].(string)
			}
		}
	}
	if key == "" {
		response.Error(w, http.StatusBadRequest, "NO_KEY", "no API key provided or stored to test", nil)
		return
	}
	if h.aiManager == nil {
		response.Error(w, http.StatusServiceUnavailable, "UNAVAILABLE", "AI manager not configured", nil)
		return
	}
	if err := h.aiManager.Test(r.Context(), key, base); err != nil {
		response.JSON(w, http.StatusOK, map[string]interface{}{"ok": false, "message": err.Error()}, nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"ok": true, "message": "Connection successful"}, nil)
}

func (h *AdminHandler) ListAuditLogs(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}

	p := parseAuditParams(r)

	total, err := h.auditSvc.CountLogs(r.Context(), reqCtx.Identity.OrganizationID, p)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	logs, err := h.auditSvc.ListLogsAdvanced(r.Context(), reqCtx.Identity.OrganizationID, p)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	totalPages := 1
	if p.Limit > 0 {
		totalPages = (total + p.Limit - 1) / p.Limit
	}
	page := 1
	if p.Limit > 0 {
		page = (p.Offset / p.Limit) + 1
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"logs":        logs,
		"total":       total,
		"page":        page,
		"per_page":    p.Limit,
		"total_pages": totalPages,
	}, nil)
}

// ExportAuditLogs handles GET /api/audit/export?format=csv&... — returns filtered
// audit logs as a CSV download.
func (h *AdminHandler) ExportAuditLogs(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request context", nil)
		return
	}

	p := parseAuditParams(r)
	// Export up to 10000 rows per request (hard cap for CSV safety)
	if p.Limit > 10000 || p.Limit == 0 {
		p.Limit = 10000
	}
	p.Offset = 0

	logs, err := h.auditSvc.ListLogsAdvanced(r.Context(), reqCtx.Identity.OrganizationID, p)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="audit-export-%s.csv"`, strings.ReplaceAll(reqCtx.Identity.OrganizationID.String(), "-", "")))

	writer := csv.NewWriter(w)
	defer writer.Flush() // #nosec G104 -- csv.Writer.Flush has no error return

	// Header row
	_ = writer.Write([]string{
		"Timestamp", "Actor", "Action", "Resource Type", "Resource ID",
		"Endpoint", "HTTP Method", "Duration (ms)", "IP Address", "Outcome",
	})

	for _, l := range logs {
		resID := l.ResourceID
		if len(resID) > 12 {
			resID = resID[:12]
		}
		_ = writer.Write([]string{
			l.CreatedAt.Format("2006-01-02T15:04:05Z"),
			csvSafe(l.ActorName),
			csvSafe(l.Action),
			csvSafe(l.ResourceType),
			csvSafe(resID),
			csvSafe(l.Endpoint),
			csvSafe(l.HTTPMethod),
			strconv.Itoa(l.DurationMs),
			csvSafe(l.IPAddress),
			csvSafe(l.Outcome),
		})
	}
}

// csvSafe neutralizes formula injection (CSV/Excel/Sheets execute a cell as
// a formula when it starts with =, +, -, or @): this export includes
// user-controlled fields like actor display name, so an attacker could plant
// a payload that runs when an admin later opens the export in a spreadsheet.
// Prefixing with a tab preserves the visible value while stopping the
// leading character from being interpreted as a formula start.
func csvSafe(s string) string {
	if len(s) > 0 && strings.ContainsRune("=+-@", rune(s[0])) {
		return "\t" + s
	}
	return s
}

// parseAuditParams extracts all audit query parameters from the request.
func parseAuditParams(r *http.Request) platform.AuditListParams {
	q := r.URL.Query()

	page, _ := strconv.Atoi(q.Get("page"))
	perPage, _ := strconv.Atoi(q.Get("per_page"))
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 200 {
		perPage = 25
	}

	return platform.AuditListParams{
		Offset:   (page - 1) * perPage,
		Limit:    perPage,
		Search:   q.Get("search"),
		Actor:    q.Get("actor"),
		Action:   q.Get("action"),
		Outcome:  q.Get("outcome"),
		DateFrom: q.Get("date_from"),
		DateTo:   q.Get("date_to"),
	}
}
