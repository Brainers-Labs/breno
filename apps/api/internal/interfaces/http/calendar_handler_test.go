package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/application/calendar"
	"github.com/google/uuid"
)

func TestCalendarHandler_RequiresIdentity(t *testing.T) {
	h := NewCalendarHandler(calendar.NewService(nil))

	// ListToday
	req := httptest.NewRequest(http.MethodGet, "/api/v1/calendar/events/today", nil)
	rec := httptest.NewRecorder()
	h.ListToday(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}

	// Create
	req = httptest.NewRequest(http.MethodPost, "/api/v1/calendar/events", bytes.NewBufferString(`{}`))
	rec = httptest.NewRecorder()
	h.Create(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestCalendarHandler_Create_InvalidJSON(t *testing.T) {
	h := NewCalendarHandler(calendar.NewService(nil))
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/calendar/events", bytes.NewBufferString("{bad-json")), uuid.New())
	rec := httptest.NewRecorder()

	h.Create(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for bad json, got %d", rec.Code)
	}
}
