package commitment

import (
	"encoding/json"
	"net/http"
	"time"

	"company-brain/api/internal/intelligence/memory/domain"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"company-brain/api/internal/workspace"

	"github.com/go-chi/chi/v5"
)

type Handler struct {
	recaller Recaller
	engine   MemoryEnginePort
	wsSvc    *workspace.Service
	finder   ArtifactFinder
}

func NewHandler(recaller Recaller, wsSvc *workspace.Service, finder ...ArtifactFinder) *Handler {
	var f ArtifactFinder
	if len(finder) > 0 {
		f = finder[0]
	}
	var eng MemoryEnginePort
	if ep, ok := recaller.(MemoryEnginePort); ok {
		eng = ep
	}
	return &Handler{recaller: recaller, engine: eng, wsSvc: wsSvc, finder: f}
}

func (h *Handler) SetEngine(eng MemoryEnginePort) {
	h.engine = eng
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Post("/detect", h.Detect)
	r.Get("/due", h.Due)
	r.Get("/", h.List)
	r.Post("/", h.Create)
	r.Patch("/{id}/status", h.UpdateStatus)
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

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	wsID := reqCtx.Identity.OrganizationID

	records, err := h.recaller.Recall(r.Context(), wsID, domain.LayerLongTerm, Prefix)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	var out []*Commitment
	for _, recd := range records {
		if recd.WorkspaceIDOrOrg() != wsID {
			continue
		}
		if !isCommitmentKey(recd.Key) {
			continue
		}
		cv, err := parseCommitmentValue(recd.Value)
		if err != nil {
			continue
		}
		c := &Commitment{
			ID:            cv.ID,
			WorkspaceID:   wsID,
			Text:          cv.Text,
			DueAt:         cv.Due,
			Context:       cv.Context,
			SourceEventID: cv.SourceEventID,
			Source:        recd.Source,
			Sensitivity:   recd.Sensitivity,
			Status:        cv.Status,
			CreatedAt:     cv.CreatedAt,
			ArtifactID:    cv.ArtifactID,
			ArtifactTitle: cv.ArtifactTitle,
		}
		if h.finder != nil {
			if ef, ok := h.finder.(EnrichedArtifactFinder); ok {
				if artID, title, matched := ef.FindArtifactWithTitle(r.Context(), wsID, cv.Text); matched {
					c.ArtifactID = &artID
					c.ArtifactTitle = &title
				}
			} else if art, ok := h.finder.FindArtifact(r.Context(), wsID, cv.Text); ok {
				c.ArtifactID = &art
			}
		}
		out = append(out, c)
	}

	if out == nil {
		out = []*Commitment{}
	}
	response.JSON(w, http.StatusOK, out, nil)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	wsID := reqCtx.Identity.OrganizationID
	if h.engine == nil {
		response.Error(w, http.StatusServiceUnavailable, "ENGINE_UNAVAILABLE", "memory engine not configured", nil)
		return
	}

	var req struct {
		Text          string     `json:"text"`
		Due           *time.Time `json:"due,omitempty"`
		Context       string     `json:"context,omitempty"`
		ArtifactID    string     `json:"artifact_id,omitempty"`
		ArtifactTitle string     `json:"artifact_title,omitempty"`
		Scope         string     `json:"scope,omitempty"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid request body", nil)
		return
	}

	if req.Text == "" {
		response.Error(w, http.StatusBadRequest, "EMPTY_TEXT", "commitment text is required", nil)
		return
	}

	// Auto-detect deadline if not explicitly provided
	dueFrame := DueFrame{Due: req.Due, Context: req.Context}
	if dueFrame.Due == nil {
		_, detectedDue := DetectCommitment(req.Text)
		dueFrame.Due = detectedDue.Due
		if dueFrame.Context == "" {
			dueFrame.Context = detectedDue.Context
		}
	}

	scope := req.Scope
	switch scope {
	case "":
		scope = domain.ScopePrivate // my promises are mine unless shared
	case domain.ScopePrivate, domain.ScopeWorkspace:
	default:
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "scope must be 'private' or 'workspace'", nil)
		return
	}

	actorID := reqCtx.Identity.UserID
	env := domain.Envelope{
		WorkspaceID: wsID,
		OwnerID:     &actorID,
		Scope:       scope,
		Sensitivity: "internal",
		Category:    domain.CategoryWhatIPromised,
	}

	id, err := StoreCommitmentWithArtifact(r.Context(), h.engine, env, req.Text, dueFrame, domain.Provenance{
		CreatedBy:   actorID,
		ConnectorID: "web_manual",
		Reason:      "manual_commitment",
	}, req.ArtifactID, req.ArtifactTitle)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "STORE_FAILED", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusCreated, map[string]any{
		"id":       id,
		"text":     req.Text,
		"due":      dueFrame.Due,
		"status":   StatusPending,
		"category": domain.CategoryWhatIPromised,
	}, nil)
}

func (h *Handler) UpdateStatus(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	wsID := reqCtx.Identity.OrganizationID
	if h.engine == nil {
		response.Error(w, http.StatusServiceUnavailable, "ENGINE_UNAVAILABLE", "memory engine not configured", nil)
		return
	}

	commitmentID := chi.URLParam(r, "id")
	if commitmentID == "" {
		response.Error(w, http.StatusBadRequest, "MISSING_ID", "commitment id required", nil)
		return
	}

	var req struct {
		Status string     `json:"status"`
		Due    *time.Time `json:"due,omitempty"` // set to snooze: a later due, reset to pending
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid request body", nil)
		return
	}
	if req.Due != nil && !req.Due.After(time.Now()) {
		response.Error(w, http.StatusBadRequest, "INVALID_DUE", "due must be in the future", nil)
		return
	}

	if req.Status == "" {
		// A bare PATCH marks done, as before; PATCH {"due": ...} alone is a
		// snooze, which should never leave the commitment marked done.
		if req.Due != nil {
			req.Status = StatusPending
		} else {
			req.Status = StatusDone
		}
	}

	if err := UpdateCommitmentStatus(r.Context(), h.engine, h.recaller, wsID, commitmentID, req.Status, req.Due); err != nil {
		response.Error(w, http.StatusInternalServerError, "UPDATE_FAILED", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"id":     commitmentID,
		"status": req.Status,
		"due":    req.Due,
	}, nil)
}
