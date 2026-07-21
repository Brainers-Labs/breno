package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/application/hygiene"
	"github.com/google/uuid"
	"log/slog"
)

func TestHygieneHandler_Run_RequiresIdentity(t *testing.T) {
	h := NewHygieneHandler(hygiene.NewService(nil, slog.Default()))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/hygiene/run", nil)
	rec := httptest.NewRecorder()

	h.Run(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

// The pruning job is destructive housekeeping — a non-admin must never be
// able to trigger it, even with a valid, authenticated identity.
func TestHygieneHandler_Run_RequiresOrgAdmin(t *testing.T) {
	h := NewHygieneHandler(hygiene.NewService(nil, slog.Default()))
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/hygiene/run", nil), uuid.New())
	rec := httptest.NewRecorder()

	h.Run(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for a non-admin identity, got %d", rec.Code)
	}
}
