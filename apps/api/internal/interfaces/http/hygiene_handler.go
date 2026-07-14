package http

import (
	"net/http"

	"company-brain/api/internal/application/hygiene"
	"company-brain/api/internal/shared/response"
)

// HygieneHandler exposes the P8 knowledge pruning job.
type HygieneHandler struct {
	svc *hygiene.Service
}

func NewHygieneHandler(svc *hygiene.Service) *HygieneHandler {
	return &HygieneHandler{svc: svc}
}

// Run — POST /api/v1/hygiene/run: one pruning pass for the caller's org.
// Org admins only: pruning is destructive housekeeping, not a user feature.
func (h *HygieneHandler) Run(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	if !isOrgAdmin(r) {
		response.Error(w, http.StatusForbidden, "FORBIDDEN", "org admin role required", nil)
		return
	}
	rep, err := h.svc.Run(r.Context(), orgID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "HYGIENE_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, rep, nil)
}
