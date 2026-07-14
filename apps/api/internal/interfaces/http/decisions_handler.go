package http

import (
	"net/http"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/shared/response"
)

// DecisionsHandler serves the dashboard's "needs your decision" surface
// (P7.2): every human-review queue the platform accumulates, in one call.
type DecisionsHandler struct {
	pg *postgres.Client
}

func NewDecisionsHandler(pg *postgres.Client) *DecisionsHandler {
	return &DecisionsHandler{pg: pg}
}

// Summary returns org-scoped counts for each open decision queue.
func (h *DecisionsHandler) Summary(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}

	out := map[string]int{}
	count := func(key, sql string) {
		var n int
		if err := h.pg.Pool.QueryRow(r.Context(), sql, orgID).Scan(&n); err == nil {
			out[key] = n
		} else {
			out[key] = 0
		}
	}
	count("merge_candidates", `SELECT count(*) FROM entity_merge_candidates WHERE org_id=$1 AND status='pending'`)
	count("relationship_proposals", `SELECT count(*) FROM relationship_candidates WHERE org_id=$1 AND status='pending'`)
	count("open_conflicts", `SELECT count(*) FROM knowledge_conflicts WHERE org_id=$1 AND status='pending_review'`)
	count("suspended_workflows", `SELECT count(*) FROM workflow_runs WHERE org_id=$1 AND status='Suspended'`)

	total := 0
	for _, v := range out {
		total += v
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{
		"total":  total,
		"queues": out,
	}, nil)
}
