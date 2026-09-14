package actions

import (
	"encoding/json"
	"net/http"

	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"company-brain/api/internal/workspace"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Handler struct {
	svc   *Service
	wsSvc *workspace.Service
}

func NewHandler(svc *Service, wsSvc *workspace.Service) *Handler {
	return &Handler{svc: svc, wsSvc: wsSvc}
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Post("/request", h.Request)
	r.Post("/prepare", h.Prepare)
	r.Post("/{id}/confirm", h.Confirm)
	r.Post("/{id}/deny", h.Deny)
	r.Post("/{id}/execute", h.Execute)
	r.Get("/{id}", h.Get)
	r.Get("/", h.List)
}

func (h *Handler) Prepare(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var req struct {
		WorkspaceID  string `json:"workspace_id"`
		ConnectorKey string `json:"connector_key"`
		ActionName   string `json:"action"`
		Prompt       string `json:"prompt"`
		Context      string `json:"context,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid body", nil)
		return
	}
	wsID, err := uuid.Parse(req.WorkspaceID)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid workspace_id", nil)
		return
	}
	actor := reqCtx.Identity.UserID
	ws, err := h.resolveWorkspace(r, wsID)
	if err != nil {
		response.Error(w, http.StatusForbidden, "WORKSPACE_DENIED", err.Error(), nil)
		return
	}
	roleIDs := roleIDsFromContext(reqCtx)
	a, err := h.svc.PrepareAction(r.Context(), *ws, actor, roleIDs, req.ConnectorKey, req.ActionName, req.Prompt, req.Context)
	if err != nil {
		if err == ErrToolNotAllowedForWorkspace {
			response.Error(w, http.StatusForbidden, "TOOL_NOT_ALLOWED", err.Error(), nil)
			return
		}
		if err == ErrNotMember {
			response.Error(w, http.StatusForbidden, "NOT_MEMBER", err.Error(), nil)
			return
		}
		response.Error(w, http.StatusForbidden, "PREPARE_DENIED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusAccepted, a, nil)
}

func (h *Handler) Request(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var req struct {
		WorkspaceID  string          `json:"workspace_id"`
		ConnectorKey string          `json:"connector_key"`
		ActionName   string          `json:"action"`
		Payload      json.RawMessage `json:"payload"`
		MaxLevel     *int            `json:"max_level,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid body", nil)
		return
	}
	wsID, err := uuid.Parse(req.WorkspaceID)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid workspace_id", nil)
		return
	}
	actor := reqCtx.Identity.UserID
	ws, err := h.resolveWorkspace(r, wsID)
	if err != nil {
		response.Error(w, http.StatusForbidden, "WORKSPACE_DENIED", err.Error(), nil)
		return
	}
	roleIDs := roleIDsFromContext(reqCtx)
	var prefs map[string]int
	if req.MaxLevel != nil {
		prefs = map[string]int{"max_level": *req.MaxLevel}
	}
	a, err := h.svc.RequestActionWithPrefs(r.Context(), *ws, actor, roleIDs, req.ConnectorKey, req.ActionName, req.Payload, prefs)
	if err != nil {
		if err == ErrToolNotAllowedForWorkspace {
			response.Error(w, http.StatusForbidden, "TOOL_NOT_ALLOWED", err.Error(), nil)
			return
		}
		if err == ErrNotMember {
			response.Error(w, http.StatusForbidden, "NOT_MEMBER", err.Error(), nil)
			return
		}
		response.Error(w, http.StatusForbidden, "ACTION_DENIED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusAccepted, a, nil)
}

func (h *Handler) Confirm(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid id", nil)
		return
	}
	a, err := h.svc.ConfirmAction(r.Context(), id, reqCtx.Identity.UserID)
	if err != nil {
		response.Error(w, http.StatusForbidden, "CONFIRM_DENIED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, a, nil)
}

func (h *Handler) Deny(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid id", nil)
		return
	}
	a, err := h.svc.DenyAction(r.Context(), id, reqCtx.Identity.UserID)
	if err != nil {
		response.Error(w, http.StatusForbidden, "DENY_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, a, nil)
}

func (h *Handler) Execute(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid id", nil)
		return
	}
	roleIDs := roleIDsFromContext(reqCtx)
	a, result, err := h.svc.ExecuteAction(r.Context(), id, reqCtx.Identity.UserID, roleIDs)
	if err != nil {
		if err == ErrNotApproved {
			response.Error(w, http.StatusForbidden, "NOT_APPROVED", err.Error(), nil)
			return
		}
		if err == ErrToolNotAllowedForWorkspace {
			response.Error(w, http.StatusForbidden, "TOOL_NOT_ALLOWED", err.Error(), nil)
			return
		}
		response.Error(w, http.StatusForbidden, "EXECUTE_DENIED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"action": a, "result": json.RawMessage(result)}, nil)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid id", nil)
		return
	}
	a, err := h.svc.Get(r.Context(), id)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, a, nil)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	wsIDStr := r.URL.Query().Get("workspace_id")
	if wsIDStr == "" {
		wsIDStr = reqCtx.Identity.OrganizationID.String()
	}
	wsID, err := uuid.Parse(wsIDStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid workspace_id", nil)
		return
	}
	items, err := h.svc.ListByWorkspace(r.Context(), wsID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	if items == nil {
		items = []*Action{}
	}
	response.JSON(w, http.StatusOK, items, nil)
}

func (h *Handler) resolveWorkspace(r *http.Request, wsID uuid.UUID) (*workspace.Workspace, error) {
	if h.wsSvc == nil {
		return &workspace.Workspace{ID: wsID, Type: workspace.TypeOrganization}, nil
	}
	ws, err := h.wsSvc.Get(r.Context(), wsID)
	if err != nil {
		return nil, err
	}
	reqCtx := types.FromContext(r.Context())
	if reqCtx != nil && reqCtx.Identity != nil {
		ok, err := h.wsSvc.IsMember(r.Context(), reqCtx.Identity.UserID, wsID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrNotMember
		}
	}
	return ws, nil
}

func roleIDsFromContext(reqCtx *types.RequestContext) []uuid.UUID {
	if reqCtx == nil || reqCtx.Identity == nil {
		return nil
	}
	out := make([]uuid.UUID, 0, len(reqCtx.Identity.Roles))
	for _, role := range reqCtx.Identity.Roles {
		if role.ID != uuid.Nil {
			out = append(out, role.ID)
		}
	}
	return out
}
