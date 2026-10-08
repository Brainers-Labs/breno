package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"company-brain/api/internal/application/platform"
)

func newTestOAuthHandler() *OAuthHandler {
	return NewOAuthHandler(platform.NewOAuthService(nil, platform.NewOAuthConfig("https://api.breno.test", "https://app.breno.test")))
}

func TestOAuthMetadataDocuments(t *testing.T) {
	h := newTestOAuthHandler()

	rec := httptest.NewRecorder()
	h.ProtectedResourceMetadata(rec, httptest.NewRequest(http.MethodGet, "/.well-known/oauth-protected-resource/mcp", nil))
	var prm map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &prm); err != nil {
		t.Fatalf("prm json: %v", err)
	}
	if prm["resource"] != "https://api.breno.test/mcp" {
		t.Fatalf("resource = %v", prm["resource"])
	}
	for _, k := range []string{"authorization_servers", "scopes_supported", "bearer_methods_supported"} {
		if _, ok := prm[k].([]any); !ok {
			t.Errorf("protected resource metadata missing array %s", k)
		}
	}

	rec = httptest.NewRecorder()
	h.AuthorizationServerMetadata(rec, httptest.NewRequest(http.MethodGet, "/.well-known/oauth-authorization-server", nil))
	var asm map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &asm); err != nil {
		t.Fatalf("asm json: %v", err)
	}
	for _, k := range []string{"issuer", "authorization_endpoint", "token_endpoint", "registration_endpoint", "revocation_endpoint"} {
		if s, _ := asm[k].(string); !strings.HasPrefix(s, "https://api.breno.test") {
			t.Errorf("%s = %v", k, asm[k])
		}
	}
	for _, k := range []string{"code_challenge_methods_supported", "grant_types_supported", "response_types_supported", "token_endpoint_auth_methods_supported", "scopes_supported"} {
		if _, ok := asm[k].([]any); !ok {
			t.Errorf("authorization server metadata missing array %s", k)
		}
	}
}

// Invalid redirect URIs are rejected before anything touches the database.
func TestOAuthRegisterRejectsBadRedirects(t *testing.T) {
	h := newTestOAuthHandler()
	for _, body := range []string{
		`{"redirect_uris":["http://evil.example.com/cb"],"token_endpoint_auth_method":"none"}`,
		`{"redirect_uris":[],"token_endpoint_auth_method":"none"}`,
		`{"redirect_uris":["https://claude.ai/cb#x"]}`,
		`not json`,
	} {
		rec := httptest.NewRecorder()
		h.Register(rec, httptest.NewRequest(http.MethodPost, "/oauth/register", strings.NewReader(body)))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d", body, rec.Code)
		}
		var e map[string]string
		_ = json.Unmarshal(rec.Body.Bytes(), &e)
		if e["error"] != "invalid_redirect_uri" && e["error"] != "invalid_client_metadata" {
			t.Errorf("%s: error = %q", body, e["error"])
		}
	}
}
