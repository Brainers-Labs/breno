package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/application/assistant"
)

func TestBriefingHandler_RequiresIdentity(t *testing.T) {
	h := NewBriefingHandler(assistant.NewBriefingService(nil, nil, nil, nil, nil))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/assistant/briefing/today", nil)
	rec := httptest.NewRecorder()
	h.GetToday(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/assistant/briefing/refresh", nil)
	rec = httptest.NewRecorder()
	h.Refresh(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}
