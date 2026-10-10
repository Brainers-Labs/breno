package actions

import (
	"encoding/json"
	"errors"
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
	// Default to the caller's active workspace.
	wsID, err := reqCtx.Identity.OrganizationID, error(nil)
	if req.WorkspaceID != "" {
		wsID, err = uuid.Parse(req.WorkspaceID)
	}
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
		writeActionErr(w, err, "PREPARE_DENIED")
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
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid body", nil)
		return
	}
	// Default to the caller's active workspace.
	wsID, err := reqCtx.Identity.OrganizationID, error(nil)
	if req.WorkspaceID != "" {
		wsID, err = uuid.Parse(req.WorkspaceID)
	}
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
	a, err := h.svc.RequestAction(r.Context(), *ws, actor, roleIDs, req.ConnectorKey, req.ActionName, req.Payload)
	if err != nil {
		writeActionErr(w, err, "ACTION_DENIED")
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
		writeActionErr(w, err, "CONFIRM_DENIED")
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
		writeActionErr(w, err, "DENY_FAILED")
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
		writeActionErr(w, err, "EXECUTE_DENIED")
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"action": a, "result": json.RawMessage(result)}, nil)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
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
	// Only actions in the caller's active workspace are visible.
	a, err := h.svc.GetInWorkspace(r.Context(), reqCtx.Identity.OrganizationID, id)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "action not found", nil)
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
	// Only the caller's active workspace can be listed; switch workspace to
	// see another one.
	if wsID != reqCtx.Identity.OrganizationID {
		response.Error(w, http.StatusForbidden, "WORKSPACE_DENIED", "actions can only be listed for the active workspace", nil)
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

// writeActionErr maps service errors to status codes; fallback is the code
// used for any other refusal.
func writeActionErr(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, ErrToolNotAllowedForWorkspace):
		response.Error(w, http.StatusForbidden, "TOOL_NOT_ALLOWED", err.Error(), nil)
	case errors.Is(err, ErrNotMember):
		response.Error(w, http.StatusForbidden, "NOT_MEMBER", err.Error(), nil)
	case errors.Is(err, ErrPolicyDenied):
		response.Error(w, http.StatusForbidden, "POLICY_DENIED", err.Error(), nil)
	case errors.Is(err, ErrActionNotFound):
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "action not found", nil)
	case errors.Is(err, ErrNotOwner):
		response.Error(w, http.StatusForbidden, "NOT_REQUESTER", "Only the person who requested this action can do that; approvers use Approvals.", nil)
	case errors.Is(err, ErrAlreadyDecided):
		response.Error(w, http.StatusConflict, "ALREADY_DECIDED", err.Error(), nil)
	case errors.Is(err, ErrApprovalExpired):
		response.Error(w, http.StatusGone, "APPROVAL_EXPIRED", "This approval expired, so the action can no longer run.", nil)
	case isNotConnected(err):
		response.Error(w, http.StatusConflict, "CONNECTOR_NOT_CONNECTED", err.Error(), nil)
	case errors.Is(err, ErrNotApproved):
		response.Error(w, http.StatusForbidden, "NOT_APPROVED", err.Error(), nil)
	default:
		response.Error(w, http.StatusForbidden, fallback, err.Error(), nil)
	}
}

func (h *Handler) resolveWorkspace(r *http.Request, wsID uuid.UUID) (*workspace.Workspace, error) {
	if h.wsSvc == nil {
		return &workspace.Workspace{ID: wsID}, nil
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
