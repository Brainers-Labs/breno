package contextbridge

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

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Post("/request", h.Request)
	r.Post("/{id}/confirm", h.Confirm)
	r.Post("/{id}/deny", h.Deny)
	r.Post("/{id}/retrieve", h.Retrieve)
	r.Get("/{id}", h.Get)
	r.Get("/", h.List)
	r.Post("/detect", h.Detect)
}

func (h *Handler) Request(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var req struct {
		SourceWorkspaceID string `json:"source_workspace_id"`
		TargetWorkspaceID string `json:"target_workspace_id"`
		Reason            string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid body", nil)
		return
	}
	src, err := uuid.Parse(req.SourceWorkspaceID)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid source_workspace_id", nil)
		return
	}
	tgt, err := uuid.Parse(req.TargetWorkspaceID)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid target_workspace_id", nil)
		return
	}
	actor := reqCtx.Identity.UserID
	b, err := h.svc.RequestBridge(r.Context(), src, tgt, actor, req.Reason)
	if err != nil {
		response.Error(w, http.StatusForbidden, "BRIDGE_DENIED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusAccepted, b, nil)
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
	b, err := h.svc.ConfirmBridge(r.Context(), id, reqCtx.Identity.UserID)
	if err != nil {
		response.Error(w, http.StatusForbidden, "CONFIRM_DENIED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, b, nil)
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
	b, err := h.svc.DenyBridge(r.Context(), id, reqCtx.Identity.UserID)
	if err != nil {
		response.Error(w, http.StatusForbidden, "DENY_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, b, nil)
}

func (h *Handler) Retrieve(w http.ResponseWriter, r *http.Request) {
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
	var req struct {
		Query string `json:"query"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	roleIDs := roleIDsFromContext(reqCtx)
	records, err := h.svc.RetrieveWithBridge(r.Context(), id, reqCtx.Identity.UserID, roleIDs, req.Query)
	if err != nil {
		if err == ErrNotConsented || err == ErrExpired {
			response.Error(w, http.StatusForbidden, "NOT_CONSENTED", err.Error(), nil)
			return
		}
		response.Error(w, http.StatusForbidden, "RETRIEVE_DENIED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, records, nil)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid id", nil)
		return
	}
	b, err := h.svc.Get(r.Context(), id)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, b, nil)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	items, err := h.svc.List(r.Context(), reqCtx.Identity.UserID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	if items == nil {
		items = []*BridgeRequest{}
	}
	response.JSON(w, http.StatusOK, items, nil)
}

func (h *Handler) Detect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Content           string `json:"content"`
		TargetWorkspaceID string `json:"target_workspace_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid body", nil)
		return
	}
	found := ContainsAcme(req.Content)
	msg := ""
	if found {
		name := ""
		if req.TargetWorkspaceID != "" {
			name = "work"
		}
		msg = ProposalMessage(name)
	}
	response.JSON(w, http.StatusOK, map[string]any{"found": found, "message": msg, "keyword": "Acme"}, nil)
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
