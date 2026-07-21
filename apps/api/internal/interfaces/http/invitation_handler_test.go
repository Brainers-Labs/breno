package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/application/platform"
	"github.com/google/uuid"
)

// Admin-only access to CreateInvitation/ListInvitations/ApproveRequest/
// RevokeInvitation is enforced at the router level (RequirePermission in
// bootstrap.go), not inside the handler — these tests cover the handler's
// own identity/validation logic instead.

func newTestInvitationHandler() *InvitationHandler {
	return NewInvitationHandler(platform.NewInvitationService(nil))
}

func TestInvitationHandler_CreateInvitation_RequiresIdentity(t *testing.T) {
	h := newTestInvitationHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/organizations/invitations", bytes.NewBufferString(`{}`))
	rec := httptest.NewRecorder()

	h.CreateInvitation(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestInvitationHandler_CreateInvitation_InvalidJSONBody(t *testing.T) {
	h := newTestInvitationHandler()
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/organizations/invitations", bytes.NewBufferString("{not json")), uuid.New())
	rec := httptest.NewRecorder()

	h.CreateInvitation(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestInvitationHandler_ListInvitations_RequiresIdentity(t *testing.T) {
	h := newTestInvitationHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/organizations/invitations", nil)
	rec := httptest.NewRecorder()

	h.ListInvitations(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestInvitationHandler_ApproveRequest_InvalidID(t *testing.T) {
	h := newTestInvitationHandler()
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodPost, "/api/v1/organizations/invitations/x/approve", nil), "id", "not-a-uuid"), uuid.New())
	rec := httptest.NewRecorder()

	h.ApproveRequest(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a malformed invitation id, got %d", rec.Code)
	}
}

func TestInvitationHandler_RevokeInvitation_InvalidID(t *testing.T) {
	h := newTestInvitationHandler()
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodDelete, "/api/v1/organizations/invitations/x", nil), "id", "not-a-uuid"), uuid.New())
	rec := httptest.NewRecorder()

	h.RevokeInvitation(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a malformed invitation id, got %d", rec.Code)
	}
}

func TestInvitationHandler_AcceptInvitation_RequiresIdentity(t *testing.T) {
	h := newTestInvitationHandler()
	req := withURLParam(httptest.NewRequest(http.MethodPost, "/api/v1/invitations/x/accept", nil), "token", "some-token")
	rec := httptest.NewRecorder()

	h.AcceptInvitation(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestInvitationHandler_RequestToJoin_RequiresIdentity(t *testing.T) {
	h := newTestInvitationHandler()
	req := withURLParam(httptest.NewRequest(http.MethodPost, "/api/v1/invitations/x/request", nil), "token", "some-token")
	rec := httptest.NewRecorder()

	h.RequestToJoin(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}
