package http

import (
	"net/http"
	"time"

	"company-brain/api/internal/application/assistant"
	"company-brain/api/internal/shared/response"
)

type BriefingHandler struct {
	svc *assistant.BriefingService
}

func NewBriefingHandler(svc *assistant.BriefingService) *BriefingHandler {
	return &BriefingHandler{svc: svc}
}

func (h *BriefingHandler) GetToday(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}

	date := time.Now().UTC()
	if q := r.URL.Query().Get("date"); q != "" {
		if parsed, err := time.Parse("2006-01-02", q); err == nil {
			date = parsed
		}
	}

	force := r.URL.Query().Get("force") == "true"

	briefing, err := h.svc.GetOrSynthesizeDailyBriefing(r.Context(), id.OrganizationID, id.UserID, date, force)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, briefing, nil)
}

func (h *BriefingHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}

	date := time.Now().UTC()
	briefing, err := h.svc.GetOrSynthesizeDailyBriefing(r.Context(), id.OrganizationID, id.UserID, date, true)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, briefing, nil)
}
