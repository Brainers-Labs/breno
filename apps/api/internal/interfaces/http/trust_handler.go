package http

import (
	"company-brain/api/internal/application/search"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"company-brain/api/internal/shared/response"
	appTrust "company-brain/api/internal/trust"
	"github.com/go-chi/chi/v5"
)

// SetLearningService enables memory finalization on conflict resolution (P6).
func (h *TrustHandler) SetLearningService(l *search.LearningService) { h.learning = l }

type TrustHandler struct {
	engine   *appTrust.TrustEngine
	learning *search.LearningService // optional — P6 conflict finalization
}

func NewTrustHandler(engine *appTrust.TrustEngine) *TrustHandler {
	return &TrustHandler{engine: engine}
}

func (h *TrustHandler) GetEntityScore(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	entityType := r.URL.Query().Get("type")
	if entityType == "" {
		entityType = "chunk"
	}

	score, err := h.engine.GetTrustScore(r.Context(), id, entityType)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "trust score not found for entity", nil)
		return
	}

	response.JSON(w, http.StatusOK, score, nil)
}

func (h *TrustHandler) GetConflicts(w http.ResponseWriter, r *http.Request) {
	conflicts, err := h.engine.GetConflicts(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, conflicts, nil)
}

func (h *TrustHandler) GetProvenance(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	provenances, err := h.engine.GetEntityProvenance(r.Context(), id)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	if len(provenances) == 0 {
		// Try search provenance
		sp, err2 := h.engine.GetSearchProvenance(r.Context(), id)
		if err2 == nil && len(sp) > 0 {
			response.JSON(w, http.StatusOK, sp, nil)
			return
		}
	}
	response.JSON(w, http.StatusOK, provenances, nil)
}

func (h *TrustHandler) GetReasoning(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	traces, err := h.engine.GetReasoningTraces(r.Context(), id)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, traces, nil)
}

func (h *TrustHandler) GetExplain(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	traces, err := h.engine.GetReasoningTraces(r.Context(), id)
	if err != nil || len(traces) == 0 {
		response.JSON(w, http.StatusOK, map[string]string{
			"explanation": "No reasoning traces available to explain the cognitive execution path of this action.",
		}, nil)
		return
	}

	var builder []string
	builder = append(builder, fmt.Sprintf("Explanation trace for request execution ID: %s", id))
	for _, t := range traces {
		builder = append(builder, fmt.Sprintf("- Step: %s: %s (Confidence bounds: %.2f)", t.StepName, t.StepDescription, t.ConfidenceBounds))
	}

	response.JSON(w, http.StatusOK, map[string]string{
		"explanation": strings.Join(builder, "\n"),
		"details":     fmt.Sprintf("Execution steps: %d", len(traces)),
	}, nil)
}

func (h *TrustHandler) GetAlerts(w http.ResponseWriter, r *http.Request) {
	alerts, err := h.engine.GetAlerts(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, alerts, nil)
}

// AddComment attaches an attributed comment to a document/entity/conflict (P6.2).
func (h *TrustHandler) AddComment(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	var payload struct {
		TargetType string `json:"target_type"` // document | entity | conflict
		TargetID   string `json:"target_id"`
		Body       string `json:"body"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || strings.TrimSpace(payload.Body) == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "target_type, target_id and body are required", nil)
		return
	}
	switch payload.TargetType {
	case "document", "entity", "conflict":
	default:
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "target_type must be document, entity or conflict", nil)
		return
	}
	var id string
	err := h.engine.DB().Pool.QueryRow(r.Context(), `
		INSERT INTO knowledge_comments (org_id, target_type, target_id, author_id, body)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		orgID, payload.TargetType, payload.TargetID, userIDFromRequest(r), payload.Body).Scan(&id)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusCreated, map[string]string{"id": id}, nil)
}

// ListComments returns the attributed discussion for a target (P6.2).
func (h *TrustHandler) ListComments(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	targetType := r.URL.Query().Get("target_type")
	targetID := r.URL.Query().Get("target_id")
	rows, err := h.engine.DB().Pool.Query(r.Context(), `
		SELECT c.id, c.author_id, coalesce(u.name, u.email, c.author_id::text), c.body, c.created_at
		FROM knowledge_comments c
		LEFT JOIN users u ON u.id = c.author_id
		WHERE c.org_id = $1 AND c.target_type = $2 AND c.target_id = $3
		ORDER BY c.created_at`, orgID, targetType, targetID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	defer rows.Close()
	type comment struct {
		ID        string    `json:"id"`
		AuthorID  string    `json:"author_id"`
		Author    string    `json:"author"`
		Body      string    `json:"body"`
		CreatedAt time.Time `json:"created_at"`
	}
	var out []comment
	for rows.Next() {
		var c comment
		if rows.Scan(&c.ID, &c.AuthorID, &c.Author, &c.Body, &c.CreatedAt) == nil {
			out = append(out, c)
		}
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"count": len(out), "comments": out}, nil)
}

func (h *TrustHandler) ResolveConflict(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var payload struct {
		Notes      string `json:"notes"`
		ResolvedBy string `json:"resolved_by"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), nil)
		return
	}

	// Resolver attribution comes from the authenticated identity, not the
	// payload — resolutions are accountable (P6.3).
	resolvedBy := payload.ResolvedBy
	if uid := userIDFromRequest(r); uid != "" {
		resolvedBy = uid
	}

	err := h.engine.ResolveConflict(r.Context(), id, payload.Notes, resolvedBy)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	// P6.3: for user-contested corrections, the resolution becomes the
	// authoritative memory and the contested claims are superseded.
	if h.learning != nil && strings.TrimSpace(payload.Notes) != "" {
		if orgID, ok := orgFromRequest(r); ok {
			if lerr := h.learning.ResolveKnowledgeConflict(r.Context(), orgID, id, payload.Notes, resolvedBy); lerr != nil {
				slog.Warn("conflict resolved in trust layer but memory finalization failed", // #nosec G706 -- structured slog args; values are not interpolated into a format string
					"conflict", id, "error", lerr)
			}
		}
	}

	response.JSON(w, http.StatusOK, map[string]string{"status": "conflict marked resolved", "resolved_by": resolvedBy}, nil)
}

func (h *TrustHandler) GetMetrics(w http.ResponseWriter, r *http.Request) {
	metrics, errMetrics := h.engine.GetMetricsSummary(r.Context())
	if errMetrics != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", errMetrics.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, metrics, nil)
}

type MetricsSummary struct {
	AvgLatencyMS     float64 `json:"avg_latency_ms"`
	AvgTokens        float64 `json:"avg_tokens"`
	AvgHallucination float64 `json:"avg_hallucination_rate"`
	TotalQueries     int     `json:"total_queries"`
	ConflictCount    int     `json:"conflict_count"`
	AlertCount       int     `json:"alert_count"`
}
