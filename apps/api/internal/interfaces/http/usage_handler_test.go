package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/metering"
	"github.com/google/uuid"
)

func TestUsageHandler_GetUsage_RequiresIdentity(t *testing.T) {
	h := NewUsageHandler(metering.NewService(nil))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/usage", nil)
	rec := httptest.NewRecorder()

	h.GetUsage(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without an identity in context, got %d", rec.Code)
	}
}

func TestUsageHandler_GetUsage_DaysParamClampedToValidRange(t *testing.T) {
	// A metering.Service backed by a nil pool degrades to an empty rollup
	// with no error (see metering.Report), which lets this exercise the
	// query-param clamp in isolation: invalid or out-of-range values must
	// silently fall back to the 30-day default rather than 500ing or
	// misinterpreting input, and every case should reach a clean 200.
	h := NewUsageHandler(metering.NewService(nil))
	orgID := uuid.New()

	cases := []string{"", "?days=-5", "?days=0", "?days=9999", "?days=abc", "?days=7"}
	for _, query := range cases {
		t.Run(query, func(t *testing.T) {
			req := withIdentity(httptest.NewRequest(http.MethodGet, "/api/v1/usage"+query, nil), orgID)
			rec := httptest.NewRecorder()
			h.GetUsage(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("query %q: expected 200, got %d", query, rec.Code)
			}
		})
	}
}
