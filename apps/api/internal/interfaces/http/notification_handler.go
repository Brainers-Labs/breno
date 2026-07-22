package http

import (
	"net/http"
	"strconv"

	"company-brain/api/internal/application/notifications"
	"company-brain/api/internal/shared/response"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// NotificationHandler serves the in-app notifications inbox (migration 008's
// previously-dormant `notifications` table) — both scheduled reminders
// (NotificationAgent, delivered by notifications.Scheduler) and, later, any
// other feature that wants to notify a user land here identically.
type NotificationHandler struct {
	svc *notifications.Service
}

func NewNotificationHandler(svc *notifications.Service) *NotificationHandler {
	return &NotificationHandler{svc: svc}
}

func (h *NotificationHandler) userFromRequest(r *http.Request) (uuid.UUID, bool) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		return uuid.Nil, false
	}
	_, userID := mustParseOrg(orgID, r)
	return userID, userID != uuid.Nil
}

// List returns the caller's notifications (most recent first) plus their
// unread count — available to every account type, org and personal alike,
// since it's scoped to the requesting user, not to anything
// organization-specific. Defaults to the topbar bell's 50; a dedicated
// history page asks for the full ?limit=100 ListForUser allows.
func (h *NotificationHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "missing user identity", nil)
		return
	}

	limit := 50
	if q := r.URL.Query().Get("limit"); q != "" {
		if n, err := strconv.Atoi(q); err == nil && n > 0 {
			limit = n
		}
	}

	list, err := h.svc.ListForUser(r.Context(), userID, limit)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	unread, err := h.svc.UnreadCount(r.Context(), userID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"notifications": list,
		"unread_count":  unread,
	}, nil)
}

// MarkRead marks one of the caller's own notifications read. Scoping to the
// caller's own user_id (in Service.MarkRead) means a guessed id belonging to
// someone else silently matches nothing rather than leaking existence.
func (h *NotificationHandler) MarkRead(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "missing user identity", nil)
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid notification id", nil)
		return
	}
	if err := h.svc.MarkRead(r.Context(), id, userID); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"marked_read": true}, nil)
}

// MarkAllRead backs a topbar "mark all read" action.
func (h *NotificationHandler) MarkAllRead(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "missing user identity", nil)
		return
	}
	if err := h.svc.MarkAllRead(r.Context(), userID); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"marked_read": true}, nil)
}
