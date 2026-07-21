package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/infrastructure/database/postgres"
)

func TestDecisionsHandler_Summary_RequiresIdentity(t *testing.T) {
	h := NewDecisionsHandler(&postgres.Client{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/decisions/summary", nil)
	rec := httptest.NewRecorder()

	h.Summary(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}
