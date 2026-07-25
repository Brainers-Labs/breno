package http

import (
	"net/http"
	"strconv"
	"time"

	"company-brain/api/internal/metering"
	"company-brain/api/internal/shared/response"
)

// UsageHandler exposes per-org usage rollups for the caller's tenant (H5.4) —
// the export API behind billing and cost dashboards.
type UsageHandler struct {
	meter *metering.Service
}

func NewUsageHandler(meter *metering.Service) *UsageHandler {
	return &UsageHandler{meter: meter}
}

// GetUsage handles GET /api/v1/usage?days=30 — usage totals by metric for the
// caller's organization over the window (default 30 days).
func (h *UsageHandler) GetUsage(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	_, since := parseDays(r)

	rollups, err := h.meter.Report(r.Context(), orgID, since)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to compute usage", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{
		"org_id": orgID,
		"since":  since.Format(time.RFC3339),
		"usage":  rollups,
	}, nil)
}

// GetUsageByUser handles GET /api/v1/usage/users?days=30 — per-member usage
// breakdown for enterprise billing / chargeback visibility.
func (h *UsageHandler) GetUsageByUser(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	_, since := parseDays(r)

	rollups, err := h.meter.ReportByUser(r.Context(), orgID, since)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to compute per-user usage", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{
		"org_id": orgID,
		"since":  since.Format(time.RFC3339),
		"usage":  rollups,
	}, nil)
}

// parseDays extracts the ?days= query param (default 30, max 365).
func parseDays(r *http.Request) (int, time.Time) {
	days := 30
	if v := r.URL.Query().Get("days"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 365 {
			days = n
		}
	}
	return days, time.Now().AddDate(0, 0, -days)
}
