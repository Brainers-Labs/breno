package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/intelligence/policy/administration"
)

func newTestPolicyHandler() *PolicyHandler {
	return NewPolicyHandler(administration.NewPAP(nil))
}

// This is the exact gap flagged in REMAINING_PHASES.md (docs/history, removed 2026-10-18; see git history)
// (governance handlers hardcoding a mock org) — confirming it's actually
// fixed, not just documented as fixed.
func TestPolicyHandler_ListPolicies_RequiresIdentity(t *testing.T) {
	h := newTestPolicyHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/governance/policies", nil)
	rec := httptest.NewRecorder()

	h.ListPolicies(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestPolicyHandler_CreatePolicy_InvalidJSONBody(t *testing.T) {
	h := newTestPolicyHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/governance/policies", bytes.NewBufferString("{not json"))
	rec := httptest.NewRecorder()

	h.CreatePolicy(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestPolicyHandler_CreatePolicy_MissingName(t *testing.T) {
	h := newTestPolicyHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/governance/policies", bytes.NewBufferString(`{"version":"1.0"}`))
	rec := httptest.NewRecorder()

	h.CreatePolicy(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a missing policy name, got %d", rec.Code)
	}
}

func TestPolicyHandler_CreatePolicy_RequiresIdentity(t *testing.T) {
	h := newTestPolicyHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/governance/policies", bytes.NewBufferString(`{"name":"Data Retention"}`))
	rec := httptest.NewRecorder()

	h.CreatePolicy(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity (past body validation), got %d", rec.Code)
	}
}
