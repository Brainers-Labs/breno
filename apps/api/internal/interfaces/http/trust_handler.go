package http

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"company-brain/api/internal/shared/response"
	appTrust "company-brain/api/internal/trust"
	"github.com/go-chi/chi/v5"
)

type TrustHandler struct {
	engine *appTrust.TrustEngine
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

	err := h.engine.ResolveConflict(r.Context(), id, payload.Notes, payload.ResolvedBy)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"status": "conflict marked resolved"}, nil)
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
