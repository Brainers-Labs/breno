package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/application/platform"
	"github.com/google/uuid"
)

func newTestSCIMHandler() *SCIMHandler {
	return NewSCIMHandler(platform.NewUserService(nil, nil))
}

func TestSCIMHandler_CreateUser_RequiresIdentity(t *testing.T) {
	h := newTestSCIMHandler()
	req := httptest.NewRequest(http.MethodPost, "/scim/v2/Users", bytes.NewBufferString(`{}`))
	rec := httptest.NewRecorder()

	h.CreateUser(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestSCIMHandler_CreateUser_InvalidJSONBody(t *testing.T) {
	h := newTestSCIMHandler()
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/scim/v2/Users", bytes.NewBufferString("{not json")), uuid.New())
	rec := httptest.NewRecorder()

	h.CreateUser(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestSCIMHandler_CreateUser_MissingEmail(t *testing.T) {
	h := newTestSCIMHandler()
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/scim/v2/Users", bytes.NewBufferString(`{"name":{"formatted":"No Email"}}`)), uuid.New())
	rec := httptest.NewRecorder()

	h.CreateUser(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 when neither userName nor a primary email is present, got %d", rec.Code)
	}
}

func TestSCIMHandler_GetUser_InvalidID(t *testing.T) {
	h := newTestSCIMHandler()
	req := withURLParam(withIdentity(httptest.NewRequest(http.MethodGet, "/scim/v2/Users/x", nil), uuid.New()), "id", "not-a-scim-id")
	rec := httptest.NewRecorder()

	h.GetUser(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a malformed user id, got %d", rec.Code)
	}
}

func TestSCIMHandler_ListUsers_RequiresIdentity(t *testing.T) {
	h := newTestSCIMHandler()
	req := httptest.NewRequest(http.MethodGet, "/scim/v2/Users", nil)
	rec := httptest.NewRecorder()

	h.ListUsers(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestSCIMHandler_PatchUser_InvalidJSONBody(t *testing.T) {
	h := newTestSCIMHandler()
	req := withURLParam(withIdentity(httptest.NewRequest(http.MethodPatch, "/scim/v2/Users/x", bytes.NewBufferString("{not json")), uuid.New()), "id", "1")
	rec := httptest.NewRecorder()

	h.PatchUser(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestSCIMHandler_DeleteUser_InvalidID(t *testing.T) {
	h := newTestSCIMHandler()
	req := withURLParam(withIdentity(httptest.NewRequest(http.MethodDelete, "/scim/v2/Users/x", nil), uuid.New()), "id", "not-a-scim-id")
	rec := httptest.NewRecorder()

	h.DeleteUser(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a malformed user id, got %d", rec.Code)
	}
}
