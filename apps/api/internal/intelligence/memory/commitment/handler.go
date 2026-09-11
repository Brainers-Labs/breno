package commitment

import (
	"encoding/json"
	"net/http"
	"time"

	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"company-brain/api/internal/workspace"

	"github.com/go-chi/chi/v5"
)

type Handler struct {
	recaller Recaller
	wsSvc    *workspace.Service
	finder   ArtifactFinder
}

func NewHandler(recaller Recaller, wsSvc *workspace.Service, finder ...ArtifactFinder) *Handler {
	var f ArtifactFinder
	if len(finder) > 0 {
		f = finder[0]
	}
	return &Handler{recaller: recaller, wsSvc: wsSvc, finder: f}
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Post("/detect", h.Detect)
	r.Get("/due", h.Due)
}

func (h *Handler) Detect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid body", nil)
		return
	}
	detected, due := DetectCommitment(req.Text)
	level := LadderForCommitment(detected)
	response.JSON(w, http.StatusOK, map[string]any{
		"detected": detected,
		"due":      due.Due,
		"context":  due.Context,
		"level":    level,
	}, nil)
}

func (h *Handler) Due(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	wsID := reqCtx.Identity.OrganizationID
	if h.wsSvc != nil {
		if ok, _ := h.wsSvc.IsMember(r.Context(), reqCtx.Identity.UserID, wsID); !ok {
			response.Error(w, http.StatusForbidden, "FORBIDDEN", "not a member of workspace", nil)
			return
		}
	}
	horizonStr := r.URL.Query().Get("horizon")
	horizon := 24 * time.Hour
	if horizonStr != "" {
		if d, err := time.ParseDuration(horizonStr); err == nil {
			horizon = d
		}
	}
	commitments, err := ResurfaceWithArtifact(r.Context(), h.recaller, wsID, reqCtx.Identity.UserID, time.Now(), horizon, h.finder)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	if commitments == nil {
		response.JSON(w, http.StatusOK, []any{}, nil)
		return
	}
	response.JSON(w, http.StatusOK, commitments, nil)
}
