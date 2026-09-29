package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"company-brain/api/internal/intelligence/memory/application"
	"company-brain/api/internal/intelligence/memory/domain"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"sort"
)

type MemoryHandler struct {
	engine     *application.MemoryEngine
	classifier *application.TaxonomyClassifier
}

func NewMemoryHandler(engine *application.MemoryEngine) *MemoryHandler {
	return &MemoryHandler{
		engine:     engine,
		classifier: application.NewTaxonomyClassifier(nil),
	}
}

func (h *MemoryHandler) SetClassifier(c *application.TaxonomyClassifier) {
	h.classifier = c
}

// RegisterRoutes registers the memory engine HTTP endpoints
func (h *MemoryHandler) RegisterRoutes(r chi.Router) {
	r.Post("/remember", h.Remember)
	r.Post("/recall", h.Recall)
	r.Post("/forget", h.Forget)
	r.Post("/reinforce", h.Reinforce)
	r.Post("/consolidate", h.Consolidate)
	r.Post("/feedback", h.Feedback)
	r.Get("/patterns", h.GetPatterns)
	r.Get("/metrics", h.GetMetrics)
	r.Get("/history/{id}", h.GetHistory)
	r.Get("/versions", h.Versions)
	r.Get("/taxonomy", h.GetTaxonomy)
	r.Post("/classify", h.Classify)

	r.Route("/decision", func(r chi.Router) {
		r.Post("/", h.RecordDecision)
		r.Get("/", h.ListDecisions)
		r.Get("/{id}", h.GetDecision)
	})

	r.Route("/conversation", func(r chi.Router) {
		r.Post("/", h.SaveConversation)
		r.Get("/{sessionId}", h.GetConversation)
	})

	r.Get("/timeline", h.GetTimeline)
	r.Get("/explain/{id}", h.ExplainMemory)
}

func (h *MemoryHandler) getIdentity(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request", nil)
		return uuid.Nil, uuid.Nil, false
	}
	return reqCtx.Identity.OrganizationID, reqCtx.Identity.UserID, true
}

func (h *MemoryHandler) Remember(w http.ResponseWriter, r *http.Request) {
	orgID, userID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	var req struct {
		Layer      domain.MemoryLayer      `json:"layer"`
		Key        string                  `json:"key"`
		Value      json.RawMessage         `json:"value"`
		Reason     string                  `json:"reason"`
		DocumentID string                  `json:"document_id"`
		Category   domain.PersonalCategory `json:"category,omitempty"`
		Scope      string                  `json:"scope,omitempty"`
		// ValidFrom is when the fact became true (RFC 3339 or YYYY-MM-DD);
		// defaults to now.
		ValidFrom string `json:"valid_from,omitempty"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body", nil)
		return
	}
	var validFrom *time.Time
	if req.ValidFrom != "" {
		t, err := parseValidFrom(req.ValidFrom)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "valid_from must be RFC 3339 or YYYY-MM-DD", nil)
			return
		}
		validFrom = &t
	}

	if req.Layer == "" {
		req.Layer = domain.LayerLongTerm
	}
	// What a person asks Breno to remember is theirs until they share it.
	switch req.Scope {
	case "":
		req.Scope = domain.ScopePrivate
	case domain.ScopePrivate, domain.ScopeWorkspace:
	default:
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "scope must be 'private' or 'workspace'", nil)
		return
	}

	// Auto-classify if category is missing
	if req.Category == "" && h.classifier != nil {
		contentToClassify := req.Key
		if len(req.Value) > 0 {
			contentToClassify += " " + string(req.Value)
		}
		res := h.classifier.Classify(r.Context(), contentToClassify)
		req.Category = res.Category
	}

	prov := domain.Provenance{
		CreatedBy:  userID,
		Reason:     req.Reason,
		DocumentID: req.DocumentID,
		Model:      "GLM",
		Prompt:     "Observe CLI remember instruction",
	}

	env := domain.Envelope{
		WorkspaceID: orgID,
		OwnerID:     &userID,
		Sensitivity: "internal",
		Scope:       req.Scope,
		Category:    req.Category,
	}

	// A fact that changes is superseded (history kept), never overwritten.
	res, err := h.engine.RememberFact(r.Context(), orgID, req.Layer, req.Key, req.Value, prov, env, validFrom)
	switch {
	case errors.Is(err, domain.ErrNotVisible):
		response.Error(w, http.StatusConflict, "KEY_IN_USE", "a private memory with this key belongs to someone else", nil)
		return
	case errors.Is(err, domain.ErrInvalidValidity):
		response.Error(w, http.StatusBadRequest, "INVALID_VALIDITY", "valid_from is earlier than the version it would replace", nil)
		return
	case errors.Is(err, domain.ErrStaleVersion):
		response.Error(w, http.StatusConflict, "MEMORY_CHANGED", "this fact changed while you were saving; try again", nil)
		return
	case err != nil:
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	out := map[string]interface{}{
		"success":  true,
		"scope":    req.Scope,
		"message":  "Memory recorded successfully",
		"category": req.Category,
		"outcome":  res.Outcome,
	}
	if res.Previous != nil {
		out["previous_id"] = res.Previous.ID
		out["message"] = "Memory updated; the previous version is kept in its history"
	}
	response.JSON(w, http.StatusOK, out, nil)
}

func (h *MemoryHandler) Recall(w http.ResponseWriter, r *http.Request) {
	orgID, _, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	var req struct {
		Layer    domain.MemoryLayer      `json:"layer"`
		Category domain.PersonalCategory `json:"category,omitempty"`
		Query    string                  `json:"query"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body", nil)
		return
	}

	records, err := h.engine.RecallWithCategory(r.Context(), orgID, req.Layer, req.Category, req.Query)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, records, nil)
}

func (h *MemoryHandler) GetTaxonomy(w http.ResponseWriter, r *http.Request) {
	orgID, _, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	summary, err := h.engine.GetTaxonomySummary(r.Context(), orgID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, summary, nil)
}

func (h *MemoryHandler) Classify(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body", nil)
		return
	}

	res := h.classifier.Classify(r.Context(), req.Text)
	response.JSON(w, http.StatusOK, res, nil)
}

func (h *MemoryHandler) Forget(w http.ResponseWriter, r *http.Request) {
	orgID, _, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	var req struct {
		Layer domain.MemoryLayer `json:"layer"`
		Key   string             `json:"key"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body", nil)
		return
	}

	err := h.engine.Forget(r.Context(), orgID, req.Layer, req.Key)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{"success": true, "message": "Memory marked as forgotten"}, nil)
}

func (h *MemoryHandler) Reinforce(w http.ResponseWriter, r *http.Request) {
	orgID, userID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	var req struct {
		EntityID   string            `json:"entity_id"`
		SignalType domain.SignalType `json:"signal_type"`
		Question   string            `json:"question"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body", nil)
		return
	}

	entityUUID, err := uuid.Parse(req.EntityID)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid entity ID format", nil)
		return
	}

	err = h.engine.Reinforce(r.Context(), orgID, entityUUID, req.SignalType, req.Question, &userID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{"success": true, "message": "Reinforcement learning signal saved successfully"}, nil)
}

func (h *MemoryHandler) RecordDecision(w http.ResponseWriter, r *http.Request) {
	orgID, userID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	var req struct {
		DecisionName         string                       `json:"decision_name"`
		Description          string                       `json:"description"`
		Rationale            string                       `json:"rationale"`
		Alternatives         []domain.DecisionAlternative `json:"alternatives"`
		RejectedAlternatives []domain.DecisionAlternative `json:"rejected_alternatives"`
		Tradeoffs            string                       `json:"tradeoffs"`
		ExpectedOutcome      string                       `json:"expected_outcome"`
		ReviewDate           *time.Time                   `json:"review_date"`
		EvidenceRefs         []string                     `json:"evidence_refs"`
		// DecidedAt defaults to now; Supersedes names the decision this replaces.
		DecidedAt  *time.Time `json:"decided_at"`
		Supersedes *uuid.UUID `json:"supersedes"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body", nil)
		return
	}

	d := &domain.DecisionMemory{
		ID:                   uuid.New(),
		OrgID:                orgID,
		DecisionName:         req.DecisionName,
		Description:          req.Description,
		DecidedBy:            userID,
		Rationale:            req.Rationale,
		Alternatives:         req.Alternatives,
		RejectedAlternatives: req.RejectedAlternatives,
		Tradeoffs:            req.Tradeoffs,
		ExpectedOutcome:      req.ExpectedOutcome,
		ReviewDate:           req.ReviewDate,
		EvidenceRefs:         req.EvidenceRefs,
		CreatedAt:            time.Now(),
		UpdatedAt:            time.Now(),
	}

	if strings.TrimSpace(d.DecisionName) == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "decision_name is required", nil)
		return
	}
	d.DecidedAt = d.CreatedAt
	if req.DecidedAt != nil {
		d.DecidedAt = *req.DecidedAt
	}
	d.Status, d.SourceType, d.Supersedes = "active", "user", req.Supersedes

	err := h.engine.RecordDecision(r.Context(), d)
	if err == nil && req.Supersedes != nil {
		err = h.engine.SupersedeDecision(r.Context(), orgID, *req.Supersedes, d.ID)
	}
	if errors.Is(err, domain.ErrNotFound) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "the decision to supersede was not found", nil)
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, d, nil)
}

func (h *MemoryHandler) ListDecisions(w http.ResponseWriter, r *http.Request) {
	orgID, _, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	list, err := h.engine.ListDecisions(r.Context(), orgID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, list, nil)
}

func (h *MemoryHandler) GetDecision(w http.ResponseWriter, r *http.Request) {
	orgID, _, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid decision ID format", nil)
		return
	}

	decision, err := h.engine.GetDecision(r.Context(), orgID, id)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "decision not found", nil)
		return
	}

	response.JSON(w, http.StatusOK, decision, nil)
}

func (h *MemoryHandler) SaveConversation(w http.ResponseWriter, r *http.Request) {
	orgID, userID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	var req struct {
		SessionID          string                    `json:"session_id"`
		Messages           json.RawMessage           `json:"messages"`
		Turns              []domain.ConversationTurn `json:"turns"`
		Summaries          string                    `json:"summaries"`
		Topics             []string                  `json:"topics"`
		ReferencedEntities []string                  `json:"referenced_entities"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body", nil)
		return
	}

	sessUUID, err := uuid.Parse(req.SessionID)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid session ID format", nil)
		return
	}

	c, errGet := h.engine.GetConversation(r.Context(), orgID, sessUUID)
	if errGet != nil {
		c = &domain.ConversationMemory{
			ID:        uuid.New(),
			OrgID:     orgID,
			SessionID: sessUUID,
			UserID:    userID,
			CreatedAt: time.Now(),
		}
	}

	c.Messages = req.Messages
	c.Turns = req.Turns
	c.Summaries = req.Summaries
	c.Topics = req.Topics
	c.ReferencedEntities = req.ReferencedEntities

	err = h.engine.SaveConversation(r.Context(), c)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, c, nil)
}

func (h *MemoryHandler) GetConversation(w http.ResponseWriter, r *http.Request) {
	orgID, _, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	sessStr := chi.URLParam(r, "sessionId")
	sessUUID, err := uuid.Parse(sessStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid session ID format", nil)
		return
	}

	conv, err := h.engine.GetConversation(r.Context(), orgID, sessUUID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "conversation not found", nil)
		return
	}

	response.JSON(w, http.StatusOK, conv, nil)
}

func (h *MemoryHandler) GetTimeline(w http.ResponseWriter, r *http.Request) {
	orgID, _, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	layerStr := r.URL.Query().Get("layer")
	if layerStr == "" {
		layerStr = string(domain.LayerLongTerm)
	}

	records, err := h.engine.Recall(r.Context(), orgID, domain.MemoryLayer(layerStr), "")
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	// Sort explicitly by CreatedAt (timeline)
	sort.Slice(records, func(i, j int) bool {
		return records[i].CreatedAt.Before(records[j].CreatedAt)
	})

	response.JSON(w, http.StatusOK, records, nil)
}

func (h *MemoryHandler) ExplainMemory(w http.ResponseWriter, r *http.Request) {
	orgID, _, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid memory ID format", nil)
		return
	}

	match, errGet := h.engine.GetRecordByID(r.Context(), orgID, id)
	if errGet != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "memory record not found", nil)
		return
	}

	response.JSON(w, http.StatusOK, match, nil)
}

func (h *MemoryHandler) Consolidate(w http.ResponseWriter, r *http.Request) {
	orgID, _, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	report, err := h.engine.Consolidate(r.Context(), orgID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, report, nil)
}

func (h *MemoryHandler) Feedback(w http.ResponseWriter, r *http.Request) {
	orgID, _, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	var req struct {
		MemoryID   string `json:"memory_id"`
		Rating     string `json:"rating"`
		Correction string `json:"correction"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), nil)
		return
	}

	memoryUUID, err := uuid.Parse(req.MemoryID)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid memory ID format", nil)
		return
	}

	err = h.engine.ProcessFeedback(r.Context(), orgID, memoryUUID, req.Rating, req.Correction)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"status": "feedback processed successfully"}, nil)
}

func (h *MemoryHandler) GetPatterns(w http.ResponseWriter, r *http.Request) {
	orgID, _, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	patterns, err := h.engine.GetPatterns(r.Context(), orgID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, patterns, nil)
}

func (h *MemoryHandler) GetMetrics(w http.ResponseWriter, r *http.Request) {
	orgID, _, ok := h.getIdentity(w, r)
	if !ok {
		return
	}
	metrics, err := h.engine.Metrics(r.Context(), orgID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, metrics, nil)
}

func (h *MemoryHandler) GetHistory(w http.ResponseWriter, r *http.Request) {
	orgID, _, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid ID format", nil)
		return
	}

	res, errHistory := h.engine.GetDecayHistory(r.Context(), orgID, id)
	if errHistory != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", errHistory.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, res, nil)
}

// Versions handles GET /intelligence/memory/versions?key=…&layer=… — every
// version of a fact the caller can see, oldest first, with validity windows.
func (h *MemoryHandler) Versions(w http.ResponseWriter, r *http.Request) {
	orgID, _, ok := h.getIdentity(w, r)
	if !ok {
		return
	}
	key := r.URL.Query().Get("key")
	if key == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "key is required", nil)
		return
	}
	layer := domain.MemoryLayer(r.URL.Query().Get("layer"))
	if layer == "" {
		layer = domain.LayerLongTerm
	}
	versions, err := h.engine.History(r.Context(), orgID, layer, key)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not load history", nil)
		return
	}
	if versions == nil {
		versions = []*domain.MemoryRecord{}
	}
	response.JSON(w, http.StatusOK, versions, nil)
}

func parseValidFrom(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	return time.Parse("2006-01-02", s)
}
