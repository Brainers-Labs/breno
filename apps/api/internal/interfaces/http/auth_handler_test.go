package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/application/platform"
	"github.com/google/uuid"
)

func newTestAuthHandler() *AuthHandler {
	return NewAuthHandler(platform.NewAuthService(nil, nil, nil))
}

func TestAuthHandler_Login_InvalidJSONBody(t *testing.T) {
	h := newTestAuthHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString("{not json"))
	rec := httptest.NewRecorder()

	h.Login(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestAuthHandler_Register_InvalidEmail(t *testing.T) {
	cases := []string{
		`{"email":"","password":"longenough1"}`,
		`{"email":"not-an-email","password":"longenough1"}`,
	}
	for _, body := range cases {
		h := newTestAuthHandler()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		h.Register(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("body %q: expected 400 for an invalid email, got %d", body, rec.Code)
		}
	}
}

func TestAuthHandler_Register_WeakPassword(t *testing.T) {
	h := newTestAuthHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(`{"email":"a@b.com","password":"short"}`))
	rec := httptest.NewRecorder()

	h.Register(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a password under 8 characters, got %d", rec.Code)
	}
}

func TestAuthHandler_Register_OrganizationWorkEmail(t *testing.T) {
	h := newTestAuthHandler()
	// Personal email should be rejected when account_type is organization
	body := `{"email":"test@gmail.com","name":"Alex","password":"validpassword123","account_type":"organization","organization_name":"Acme Corp"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()

	h.Register(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 when registering organization with personal email, got %d", rec.Code)
	}
}

func TestAuthHandler_Register_OrganizationNameRequired(t *testing.T) {
	h := newTestAuthHandler()
	// Organization name must be provided when account_type is organization
	body := `{"email":"alex@acmecorp.com","name":"Alex","password":"validpassword123","account_type":"organization","organization_name":""}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()

	h.Register(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 when registering organization without organization_name, got %d", rec.Code)
	}
}

func TestAuthHandler_LoginOIDC_MissingIDToken(t *testing.T) {
	h := newTestAuthHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/oidc/login", bytes.NewBufferString(`{}`))
	rec := httptest.NewRecorder()

	h.LoginOIDC(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a missing id_token, got %d", rec.Code)
	}
}

func TestAuthHandler_ForgotPassword_MissingEmail(t *testing.T) {
	h := newTestAuthHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/forgot-password", bytes.NewBufferString(`{}`))
	rec := httptest.NewRecorder()

	h.ForgotPassword(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a missing email, got %d", rec.Code)
	}
}

func TestAuthHandler_ResetPassword_MissingToken(t *testing.T) {
	h := newTestAuthHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/reset-password", bytes.NewBufferString(`{"password":"longenough1"}`))
	rec := httptest.NewRecorder()

	h.ResetPassword(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a missing token, got %d", rec.Code)
	}
}

func TestAuthHandler_ResetPassword_WeakPassword(t *testing.T) {
	h := newTestAuthHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/reset-password", bytes.NewBufferString(`{"token":"tok","password":"short"}`))
	rec := httptest.NewRecorder()

	h.ResetPassword(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a weak password, got %d", rec.Code)
	}
}

func TestAuthHandler_Refresh_InvalidJSONBody(t *testing.T) {
	h := newTestAuthHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", bytes.NewBufferString("{not json"))
	rec := httptest.NewRecorder()

	h.Refresh(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestAuthHandler_ListOrganizations_RequiresIdentity(t *testing.T) {
	h := newTestAuthHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/organizations", nil)
	rec := httptest.NewRecorder()

	h.ListOrganizations(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestAuthHandler_CreateOrganization_RequiresIdentity(t *testing.T) {
	h := newTestAuthHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/organizations", bytes.NewBufferString(`{}`))
	rec := httptest.NewRecorder()

	h.CreateOrganization(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestAuthHandler_CreateOrganization_InvalidJSONBody(t *testing.T) {
	h := newTestAuthHandler()
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/organizations", bytes.NewBufferString("{not json")), uuid.New())
	rec := httptest.NewRecorder()

	h.CreateOrganization(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestAuthHandler_SwitchOrganization_RequiresIdentity(t *testing.T) {
	h := newTestAuthHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/organizations/switch", bytes.NewBufferString(`{}`))
	rec := httptest.NewRecorder()

	h.SwitchOrganization(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestAuthHandler_SwitchOrganization_InvalidOrgID(t *testing.T) {
	h := newTestAuthHandler()
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/organizations/switch", bytes.NewBufferString(`{"org_id":"not-a-uuid"}`)), uuid.New())
	rec := httptest.NewRecorder()

	h.SwitchOrganization(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a malformed org_id, got %d", rec.Code)
	}
}

func TestAuthHandler_Logout_RequiresIdentity(t *testing.T) {
	h := newTestAuthHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	rec := httptest.NewRecorder()

	h.Logout(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}
