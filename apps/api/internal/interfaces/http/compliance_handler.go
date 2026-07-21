package http

import (
	"net/http"
	"strconv"
	"time"

	"company-brain/api/internal/compliance"
	"company-brain/api/internal/shared/response"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// ComplianceHandler exposes GDPR data-subject requests and audit export
// (H5.5), org-scoped and admin-gated.
type ComplianceHandler struct {
	svc *compliance.Service
}

func NewComplianceHandler(svc *compliance.Service) *ComplianceHandler {
	return &ComplianceHandler{svc: svc}
}

// ExportUser handles GET /api/v1/compliance/users/{id}/export (GDPR access).
func (h *ComplianceHandler) ExportUser(w http.ResponseWriter, r *http.Request) {
	orgID, userID, ok := h.scope(w, r)
	if !ok {
		return
	}
	data, err := h.svc.ExportUser(r.Context(), orgID, userID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, data, nil)
}

// EraseUser handles DELETE /api/v1/compliance/users/{id} (GDPR erasure).
func (h *ComplianceHandler) EraseUser(w http.ResponseWriter, r *http.Request) {
	orgID, userID, ok := h.scope(w, r)
	if !ok {
		return
	}
	if err := h.svc.EraseUser(r.Context(), orgID, userID); err != nil {
		response.Error(w, http.StatusBadRequest, "ERASURE_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"status": "erased"}, nil)
}

// ExportAuditLogs handles GET /api/v1/compliance/audit-export?days=90.
func (h *ComplianceHandler) ExportAuditLogs(w http.ResponseWriter, r *http.Request) {
	orgStr, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	orgID, _ := uuid.Parse(orgStr)
	days := 90
	if v := r.URL.Query().Get("days"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 3650 {
			days = n
		}
	}
	since := time.Now().AddDate(0, 0, -days)
	logs := h.svc.ExportAuditLogs(r.Context(), orgID, since)
	response.JSON(w, http.StatusOK, map[string]interface{}{"since": since, "count": len(logs), "logs": logs}, nil)
}

func (h *ComplianceHandler) scope(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	orgStr, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return uuid.Nil, uuid.Nil, false
	}
	// GDPR export/erasure is admin-only (see type doc) — the service layer
	// only re-validates that the target belongs to the caller's org, not
	// that the caller is allowed to act on another member's data.
	if !isOrgAdmin(r) {
		response.Error(w, http.StatusForbidden, "FORBIDDEN", "org admin role required", nil)
		return uuid.Nil, uuid.Nil, false
	}
	orgID, _ := uuid.Parse(orgStr)
	userID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid user id", nil)
		return uuid.Nil, uuid.Nil, false
	}
	return orgID, userID, true
}
