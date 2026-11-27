package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"company-brain/api/internal/application/platform"

	"github.com/google/uuid"
)

type fakeAuth struct {
	err error
}

func (f *fakeAuth) Login(context.Context, string, string, string, string, string, string, string) (*platform.LoginResult, error) {
	return &platform.LoginResult{}, f.err
}
func (f *fakeAuth) Register(context.Context, string, string, string, string, string, string, string, string, string, string) (*platform.LoginResult, error) {
	return &platform.LoginResult{}, f.err
}
func (f *fakeAuth) LoginWithOIDC(context.Context, string, string, string, string, string, string) (*platform.LoginResult, error) {
	return &platform.LoginResult{}, f.err
}
func (f *fakeAuth) LoginOrRegisterWithGoogle(context.Context, string, string, string, string, string, string) (*platform.LoginResult, error) {
	return &platform.LoginResult{}, f.err
}
func (f *fakeAuth) LoginOrRegisterWithGitHub(context.Context, string, string, string, string, string, string) (*platform.LoginResult, error) {
	return &platform.LoginResult{}, f.err
}
func (f *fakeAuth) Refresh(context.Context, string, string, string, string, string, string) (*platform.LoginResult, error) {
	return &platform.LoginResult{}, f.err
}
func (f *fakeAuth) VerifyMFA(context.Context, string, string) (*platform.LoginResult, error) {
	return &platform.LoginResult{}, f.err
}
func (f *fakeAuth) RequestPasswordReset(context.Context, string, string, string) error { return f.err }
func (f *fakeAuth) ResetPassword(context.Context, string, string) error                { return f.err }
func (f *fakeAuth) VerifyEmail(context.Context, string) error                          { return f.err }
func (f *fakeAuth) ResendVerification(context.Context, uuid.UUID) error                { return f.err }
func (f *fakeAuth) ListMyOrganizations(context.Context, uuid.UUID) ([]platform.OrgSummary, error) {
	return []platform.OrgSummary{{}}, f.err
}
func (f *fakeAuth) CreateOrganizationForUser(context.Context, uuid.UUID, string, string, string, string, string, string, string) (*platform.LoginResult, error) {
	return &platform.LoginResult{}, f.err
}
func (f *fakeAuth) SwitchOrganization(context.Context, uuid.UUID, uuid.UUID, string, string, string, string, string) (*platform.LoginResult, error) {
	return &platform.LoginResult{}, f.err
}
func (f *fakeAuth) Logout(context.Context, uuid.UUID) error                    { return f.err }
func (f *fakeAuth) OIDCFrontChannelConfig() *platform.OIDCFrontChannel        { return nil }
func (f *fakeAuth) GoogleFrontChannelConfig() *platform.OIDCFrontChannel      { return nil }
func (f *fakeAuth) GitHubClientID() string                                    { return "client" }

func authPost(t *testing.T, h *AuthHandler, fn func(http.ResponseWriter, *http.Request), body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), uuid.New())
	fn(rec, req)
	return rec
}

func TestAuthHandler_SuccessPaths(t *testing.T) {
	h := NewAuthHandler(&fakeAuth{})
	cases := []struct {
		name string
		fn   func(http.ResponseWriter, *http.Request)
		body string
		want int
	}{
		{"login", h.Login, `{"email":"a@b.c","password":"secret"}`, http.StatusOK},
		{"register", h.Register, `{"email":"a@b.c","password":"secret123","name":"A"}`, http.StatusCreated},
		{"refresh", h.Refresh, `{"refresh_token":"r"}`, http.StatusOK},
		{"mfa", h.VerifyMFA, `{"mfa_token":"m","code":"1"}`, http.StatusOK},
		{"google", h.GoogleLogin, `{"id_token":"t"}`, http.StatusOK},
		{"github", h.GitHubLogin, `{"code":"c"}`, http.StatusOK},
		{"forgot", h.ForgotPassword, `{"email":"a@b.c"}`, http.StatusOK},
		{"reset", h.ResetPassword, `{"token":"t","password":"secret123"}`, http.StatusOK},
		{"verify", h.VerifyEmail, `{"token":"t"}`, http.StatusOK},
		{"resend", h.ResendVerification, ``, http.StatusOK},
		{"orgs", h.ListOrganizations, ``, http.StatusOK},
		{"create_org", h.CreateOrganization, `{"name":"X","plan":"team"}`, http.StatusCreated},
		{"switch", h.SwitchOrganization, `{"org_id":"` + uuid.NewString() + `"}`, http.StatusOK},
		{"logout", h.Logout, ``, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if rec := authPost(t, h, tc.fn, tc.body); rec.Code != tc.want {
				t.Fatalf("%s = %d: %s", tc.name, rec.Code, rec.Body)
			}
		})
	}
}

func TestAuthHandler_FailurePaths(t *testing.T) {
	h := NewAuthHandler(&fakeAuth{err: platform.ErrNotAMember})
	if rec := authPost(t, h, h.SwitchOrganization, `{"org_id":"`+uuid.NewString()+`"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("switch forbidden = %d", rec.Code)
	}
	if rec := authPost(t, h, h.Logout, ``); rec.Code != http.StatusInternalServerError {
		t.Fatalf("logout failure = %d", rec.Code)
	}
}
