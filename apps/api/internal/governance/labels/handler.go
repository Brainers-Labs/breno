package labels

import (
	"encoding/json"
	"net/http"

	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// RegisterRoutes mounts the label routes. Any member may read labels and
// grants; manage (e.g. RequirePermission("governance","manage")) guards every
// write, since a grant widens what its holder may read — a member must not be
// able to grant themselves access to restricted knowledge.
func (h *Handler) RegisterRoutes(r chi.Router, manage ...func(http.Handler) http.Handler) {
	r.Get("/", h.List)
	r.Get("/grants", h.ListGrants)
	r.Group(func(r chi.Router) {
		r.Use(manage...)
		r.Post("/", h.Create)
		r.Delete("/{id}", h.Delete)
		r.Post("/grants", h.CreateGrant)
		r.Delete("/grants/{id}", h.RevokeGrant)
	})
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	wsID := reqCtx.Identity.OrganizationID
	items, err := h.svc.ListLabels(r.Context(), wsID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	if items == nil {
		items = []*Label{}
	}
	response.JSON(w, http.StatusOK, items, nil)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var req struct {
		Name        string `json:"name"`
		Sensitivity string `json:"sensitivity"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid body", nil)
		return
	}
	wsID := reqCtx.Identity.OrganizationID
	lbl, err := h.svc.CreateLabel(r.Context(), wsID, req.Name, req.Sensitivity, req.Description, &reqCtx.Identity.UserID)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "CREATE_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusCreated, lbl, nil)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid id", nil)
		return
	}
	if err := h.svc.DeleteLabel(r.Context(), reqCtx.Identity.OrganizationID, id); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"id": idStr}, nil)
}

func (h *Handler) ListGrants(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	wsID := reqCtx.Identity.OrganizationID
	items, err := h.svc.ListGrants(r.Context(), wsID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	if items == nil {
		items = []*Grant{}
	}
	response.JSON(w, http.StatusOK, items, nil)
}

func (h *Handler) CreateGrant(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var req struct {
		LabelID string  `json:"label_id"`
		RoleID  *string `json:"role_id"`
		UserID  *string `json:"user_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid body", nil)
		return
	}
	labelID, err := uuid.Parse(req.LabelID)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid label_id", nil)
		return
	}
	wsID := reqCtx.Identity.OrganizationID
	var grant *Grant
	if req.RoleID != nil && *req.RoleID != "" {
		roleID, err := uuid.Parse(*req.RoleID)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid role_id", nil)
			return
		}
		grant, err = h.svc.GrantToRole(r.Context(), wsID, labelID, roleID, &reqCtx.Identity.UserID)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "GRANT_FAILED", err.Error(), nil)
			return
		}
	} else if req.UserID != nil && *req.UserID != "" {
		userID, err := uuid.Parse(*req.UserID)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid user_id", nil)
			return
		}
		grant, err = h.svc.GrantToUser(r.Context(), wsID, labelID, userID, &reqCtx.Identity.UserID)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "GRANT_FAILED", err.Error(), nil)
			return
		}
	} else {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "role_id or user_id required", nil)
		return
	}
	response.JSON(w, http.StatusCreated, grant, nil)
}

func (h *Handler) RevokeGrant(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid id", nil)
		return
	}
	if err := h.svc.RevokeGrant(r.Context(), reqCtx.Identity.OrganizationID, id); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"id": idStr}, nil)
}
