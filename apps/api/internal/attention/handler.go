package attention

import (
	"encoding/json"
	"net/http"

	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"company-brain/api/internal/workspace"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Handler exposes attention evaluation for manual capture flow.
// It reuses existing capture ingestion — not a new product surface.
type Handler struct {
	engine *Engine
	wsSvc  *workspace.Service
}

func NewHandler(engine *Engine, wsSvc *workspace.Service) *Handler {
	return &Handler{engine: engine, wsSvc: wsSvc}
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Post("/evaluate", h.Evaluate)
}

func (h *Handler) Evaluate(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var req struct {
		WorkspaceID string `json:"workspace_id"`
		Content     string `json:"content"`
		Title       string `json:"title"`
		Source      string `json:"source"`
		SourceURL   string `json:"source_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body", nil)
		return
	}
	wsID, err := uuid.Parse(req.WorkspaceID)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid workspace_id", nil)
		return
	}
	ws, err := h.wsSvc.Get(r.Context(), wsID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "workspace not found", nil)
		return
	}
	ok, _ := h.wsSvc.IsMember(r.Context(), reqCtx.Identity.UserID, wsID)
	if !ok {
		response.Error(w, http.StatusForbidden, "FORBIDDEN", "not a member of this workspace", nil)
		return
	}
	event := CapturedEvent{
		ID:          uuid.New(),
		WorkspaceID: ws.ID,
		ActorID:     reqCtx.Identity.UserID,
		Content:     req.Content,
		Title:       req.Title,
		Source:      req.Source,
		SourceURL:   req.SourceURL,
	}
	result, err := h.engine.Evaluate(r.Context(), *ws, reqCtx.Identity.UserID, event)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "EVALUATION_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, result, nil)
}
