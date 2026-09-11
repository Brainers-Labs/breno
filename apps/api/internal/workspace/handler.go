package workspace

import (
	"net/http"

	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Handler exposes workspace vocabulary over the existing organization storage.
// New clients use /workspaces; old /organizations remains compat (arch §7.3
// rename at interface, not database, first).
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/", h.ListWorkspaces)
	r.Get("/{id}", h.GetWorkspace)
}

func (h *Handler) ListWorkspaces(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	list, err := h.svc.ListForUser(r.Context(), reqCtx.Identity.UserID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not list workspaces", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"workspaces": list}, nil)
}

func (h *Handler) GetWorkspace(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	idStr := chi.URLParam(r, "id")
	wsID, err := parseUUID(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid workspace id", nil)
		return
	}
	ws, err := h.svc.Get(r.Context(), wsID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "workspace not found", nil)
		return
	}
	// Membership check: not in this workspace → 403 (arch §4 explicit actor)
	ok, _ := h.svc.IsMember(r.Context(), reqCtx.Identity.UserID, wsID)
	if !ok {
		response.Error(w, http.StatusForbidden, "FORBIDDEN", "not a member of this workspace", nil)
		return
	}
	response.JSON(w, http.StatusOK, ws, nil)
}

func parseUUID(s string) (uuid.UUID, error) {
	return uuid.Parse(s)
}
