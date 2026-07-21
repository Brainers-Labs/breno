package http

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	appTrust "company-brain/api/internal/trust"
	"github.com/google/uuid"
)

// Trust conflicts/alerts/metrics (GetConflicts, GetAlerts, ResolveConflict,
// GetMetrics) check no identity in this handler either — traced this the
// same way as GraphHandler before assuming a repeat of the
// processing_handler bug. It isn't one: TrustEngine's own orgScope(ctx)
// (internal/trust/engine.go) reads the org bound to context by the same
// auth middleware that populates the HTTP-layer identity
// (postgres.WithOrgID is set alongside types.ToContext in
// middleware/auth.go), and every query below filters on it as a SQL
// parameter — a context with no org yields SQL NULL, which "org_id = NULL"
// never matches, so an unauthenticated call always returns zero rows
// rather than someone else's. Confirmed by reading the actual queries and
// the middleware that populates both context keys together, not just
// trusting the doc comment.

func newTestTrustHandler() *TrustHandler {
	return NewTrustHandler(appTrust.NewTrustEngine(nil, nil, slog.Default()))
}

func TestTrustHandler_AddComment_RequiresIdentity(t *testing.T) {
	h := newTestTrustHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/trust/comments", bytes.NewBufferString(`{}`))
	rec := httptest.NewRecorder()

	h.AddComment(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestTrustHandler_AddComment_EmptyBody(t *testing.T) {
	h := newTestTrustHandler()
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/trust/comments", bytes.NewBufferString(`{"target_type":"document","target_id":"d1","body":"  "}`)), uuid.New())
	rec := httptest.NewRecorder()

	h.AddComment(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a whitespace-only body, got %d", rec.Code)
	}
}

func TestTrustHandler_AddComment_InvalidTargetType(t *testing.T) {
	h := newTestTrustHandler()
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/trust/comments", bytes.NewBufferString(`{"target_type":"widget","target_id":"d1","body":"hi"}`)), uuid.New())
	rec := httptest.NewRecorder()

	h.AddComment(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for an invalid target_type, got %d", rec.Code)
	}
}

func TestTrustHandler_ListComments_RequiresIdentity(t *testing.T) {
	h := newTestTrustHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/trust/comments", nil)
	rec := httptest.NewRecorder()

	h.ListComments(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestTrustHandler_ResolveConflict_InvalidJSONBody(t *testing.T) {
	h := newTestTrustHandler()
	req := withURLParam(httptest.NewRequest(http.MethodPost, "/api/v1/trust/conflicts/x/resolve", bytes.NewBufferString("{not json")), "id", "conflict-1")
	rec := httptest.NewRecorder()

	h.ResolveConflict(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}
