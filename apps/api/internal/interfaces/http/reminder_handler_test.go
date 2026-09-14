package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/application/notifications"
	"github.com/google/uuid"
)

func TestReminderHandler_RequiresIdentity(t *testing.T) {
	h := NewReminderHandler(notifications.NewService(nil))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/reminders/pending", nil)
	rec := httptest.NewRecorder()
	h.ListPending(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/reminders", bytes.NewBufferString(`{}`))
	rec = httptest.NewRecorder()
	h.Create(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestReminderHandler_Create_InvalidJSON(t *testing.T) {
	h := NewReminderHandler(notifications.NewService(nil))
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/reminders", bytes.NewBufferString("{invalid")), uuid.New())
	rec := httptest.NewRecorder()

	h.Create(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for bad json, got %d", rec.Code)
	}
}
