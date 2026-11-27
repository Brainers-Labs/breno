package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAuthHandler_ValidationPaths(t *testing.T) {
	h := NewAuthHandler(nil)
	cases := []struct {
		name string
		fn   func(http.ResponseWriter, *http.Request)
		body string
	}{
		{"verify_mfa_missing", h.VerifyMFA, `{}`},
		{"verify_mfa_bad_json", h.VerifyMFA, `{`},
		{"verify_email_missing", h.VerifyEmail, `{}`},
		{"google_login_missing", h.GoogleLogin, `{}`},
		{"github_login_missing", h.GitHubLogin, `{}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			tc.fn(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body)
			}
		})
	}
}
