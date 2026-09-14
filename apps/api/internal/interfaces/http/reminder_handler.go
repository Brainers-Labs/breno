package http

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"company-brain/api/internal/application/notifications"
	"company-brain/api/internal/shared/response"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type ReminderHandler struct {
	svc *notifications.Service
}

func NewReminderHandler(svc *notifications.Service) *ReminderHandler {
	return &ReminderHandler{svc: svc}
}

type createReminderRequest struct {
	Title   string    `json:"title"`
	Message string    `json:"message"`
	DueAt   time.Time `json:"due_at"`
}

func (h *ReminderHandler) Create(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}

	var req createReminderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid reminder payload: "+err.Error(), nil)
		return
	}

	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "title is required", nil)
		return
	}
	if req.DueAt.IsZero() {
		req.DueAt = time.Now().UTC().Add(time.Hour) // default to 1 hour from now
	}

	rem, err := h.svc.Schedule(r.Context(), id.OrganizationID, id.UserID, req.Title, req.Message, req.DueAt)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusCreated, rem, nil)
}

func (h *ReminderHandler) ListPending(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}

	list, err := h.svc.ListPendingForUser(r.Context(), id.UserID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"reminders": list,
		"count":     len(list),
	}, nil)
}

func (h *ReminderHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}

	remID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid reminder id", nil)
		return
	}

	if err := h.svc.CancelPending(r.Context(), remID, id.UserID); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]bool{"cancelled": true}, nil)
}

type rescheduleReminderRequest struct {
	DueAt   time.Time `json:"due_at"`
	Title   string    `json:"title,omitempty"`
	Message string    `json:"message,omitempty"`
}

func (h *ReminderHandler) Reschedule(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}

	remID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid reminder id", nil)
		return
	}

	var req rescheduleReminderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.DueAt.IsZero() {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "valid due_at required", nil)
		return
	}

	if err := h.svc.ReschedulePending(r.Context(), remID, id.UserID, req.DueAt, req.Title, req.Message); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]bool{"rescheduled": true}, nil)
}
