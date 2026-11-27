package http

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"company-brain/api/internal/application/calendar"
	"company-brain/api/internal/shared/response"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// calendarService is the slice of calendar.Service the HTTP layer needs.
type calendarService interface {
	ListEventsForDay(ctx context.Context, orgID, userID uuid.UUID, date time.Time) ([]calendar.CalendarEvent, error)
	ListEventsRange(ctx context.Context, orgID, userID uuid.UUID, start, end time.Time) ([]calendar.CalendarEvent, error)
	CreateEvent(ctx context.Context, orgID, userID uuid.UUID, req calendar.CreateEventRequest) (*calendar.CalendarEvent, error)
	GetEvent(ctx context.Context, orgID, userID, eventID uuid.UUID) (*calendar.CalendarEvent, error)
	DeleteEvent(ctx context.Context, orgID, userID, eventID uuid.UUID) error
}

type CalendarHandler struct {
	svc calendarService
}

func NewCalendarHandler(svc calendarService) *CalendarHandler {
	return &CalendarHandler{svc: svc}
}

func (h *CalendarHandler) ListToday(w http.ResponseWriter, r *http.Request) {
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

	events, err := h.svc.ListEventsForDay(r.Context(), id.OrganizationID, id.UserID, date)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"date":   date.Format("2006-01-02"),
		"events": events,
		"count":  len(events),
	}, nil)
}

func (h *CalendarHandler) ListRange(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}

	fromStr := r.URL.Query().Get("from")
	toStr := r.URL.Query().Get("to")

	now := time.Now().UTC()
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	to := from.Add(7 * 24 * time.Hour) // default 7 days

	if fromStr != "" {
		if t, err := time.Parse(time.RFC3339, fromStr); err == nil {
			from = t
		}
	}
	if toStr != "" {
		if t, err := time.Parse(time.RFC3339, toStr); err == nil {
			to = t
		}
	}

	events, err := h.svc.ListEventsRange(r.Context(), id.OrganizationID, id.UserID, from, to)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"from":   from.Format(time.RFC3339),
		"to":     to.Format(time.RFC3339),
		"events": events,
		"count":  len(events),
	}, nil)
}

func (h *CalendarHandler) Create(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}

	var req calendar.CreateEventRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid event payload: "+err.Error(), nil)
		return
	}

	evt, err := h.svc.CreateEvent(r.Context(), id.OrganizationID, id.UserID, req)
	if err != nil {
		if err == calendar.ErrMissingTitle || err == calendar.ErrInvalidTimes {
			response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusCreated, evt, nil)
}

func (h *CalendarHandler) Get(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}

	eventID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid event ID", nil)
		return
	}

	evt, err := h.svc.GetEvent(r.Context(), id.OrganizationID, id.UserID, eventID)
	if err != nil {
		if err == calendar.ErrEventNotFound {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "calendar event not found", nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, evt, nil)
}

func (h *CalendarHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}

	eventID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid event ID", nil)
		return
	}

	if err := h.svc.DeleteEvent(r.Context(), id.OrganizationID, id.UserID, eventID); err != nil {
		if err == calendar.ErrEventNotFound {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "calendar event not found", nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]bool{"deleted": true}, nil)
}
