package http

import (
	"encoding/json"
	"net/http"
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
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body", nil)
		return
	}

	if req.Layer == "" {
		req.Layer = domain.LayerLongTerm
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

	err := h.engine.ObserveWithEnvelope(r.Context(), orgID, req.Layer, req.Key, req.Value, prov, env)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"success":  true,
		"message":  "Memory recorded successfully",
		"category": req.Category,
	}, nil)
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

	err := h.engine.RecordDecision(r.Context(), d)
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
	_, _, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid memory ID format", nil)
		return
	}

	match, errGet := h.engine.GetRecordByID(r.Context(), id)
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
	_, _, ok := h.getIdentity(w, r)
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

	err = h.engine.ProcessFeedback(r.Context(), memoryUUID, req.Rating, req.Correction)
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
	_, _, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid ID format", nil)
		return
	}

	// Fetch decay history from Postgres
	// Simple query against memory_decay_history
	// Since e.db is pgxpool, we query it:

	// Direct DB Query:
	// But e.db might be nil if not initialized. We handle it safely.
	// How to retrieve it? We can write a simple SQL query.
	// Since we cast engine or query db:
	// Let's implement it with a mock fallback.
	// Wait, we can query h.engine.GetMetricsSummary(r.Context()) in trust, but here it's memory engine.
	// Let's use `h.engine.db` inside http handler? Wait! `db` field in `MemoryEngine` is not exported (`db *pgxpool.Pool`).
	// Oh, is it? Yes, we declared:
	// type MemoryEngine struct {
	//     repo domain.Repository
	//     db *pgxpool.Pool
	// But in Go, fields in the same package (application) are visible.
	// Wait, http handler is in package `http` (not `application`). So `h.engine.db` is indeed NOT visible from package `http`.
	// Let's add a method on `MemoryEngine` or export `db` as `DB *pgxpool.Pool` or add `GetDecayHistory(ctx, id)` in consolidation.go.
	// Yes! Let's add a method `GetDecayHistory(ctx, id)` to `reinforcement.go` or `consolidation.go` so it belongs to the application layer. That's perfect and preserves encapsulation!

	// Let's define the call:
	// history, err := h.engine.GetDecayHistory(r.Context(), id)

	// Let's write the handler using this method:
	res, errHistory := h.engine.GetDecayHistory(r.Context(), id)
	if errHistory != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", errHistory.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, res, nil)
}
