package interfaces

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"company-brain/api/internal/connector/application"
	"company-brain/api/internal/connector/domain"
	connOAuth "company-brain/api/internal/connector/oauth"
	"github.com/google/uuid"
)

// fakeOAuthProvider is Implemented:true and Authenticate always succeeds —
// used to exercise the callback's happy path without ever making a live
// network call to a real provider.
type fakeOAuthProvider struct {
	domain.ConnectorProvider
}

func (fakeOAuthProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{ProviderName: "faketest", DisplayName: "Fake Test", Implemented: true}
}
func (fakeOAuthProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{}
}
func (fakeOAuthProvider) Initialize(context.Context, *domain.ConnectorConfiguration) error {
	return nil
}
func (fakeOAuthProvider) Authenticate(context.Context, *domain.ConnectorCredential) error { return nil }
func (fakeOAuthProvider) Validate(context.Context) error                                  { return nil }

func newTestOAuthHandler(t *testing.T) (*ConnectorHandler, *fakeConnectorRepo) {
	t.Helper()
	repo := newFakeConnectorRepo()
	registry := application.NewConnectorRegistry()
	registry.Register(fakeOAuthProvider{})
	h := NewConnectorHandler(repo, nil, registry, nil, slog.Default())
	return h, repo
}

func TestConnectorHandler_Authorize_RequiresIdentity(t *testing.T) {
	h, _ := newTestOAuthHandler(t)
	signer, _ := connOAuth.NewStateSigner("a-test-secret-that-is-at-least-32-chars-long")
	h.SetOAuth(connOAuth.NewRegistry("https://api.example.com"), signer, "https://app.example.com")

	req := withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/connectors/oauth/github/authorize", nil), "provider", "github")
	rec := httptest.NewRecorder()
	h.Authorize(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestConnectorHandler_Authorize_NotConfiguredWithoutOAuthSetup(t *testing.T) {
	h, _ := newTestOAuthHandler(t) // SetOAuth never called
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/x", nil), "provider", "github"), uuid.New().String())
	rec := httptest.NewRecorder()
	h.Authorize(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("expected 503 when OAuth isn't wired at all, got %d", rec.Code)
	}
}

func TestConnectorHandler_Authorize_NotConfiguredForThisProvider(t *testing.T) {
	h, _ := newTestOAuthHandler(t)
	signer, _ := connOAuth.NewStateSigner("a-test-secret-that-is-at-least-32-chars-long")
	t.Setenv("CONNECTOR_GITHUB_CLIENT_ID", "")
	t.Setenv("CONNECTOR_GITHUB_CLIENT_SECRET", "")
	h.SetOAuth(connOAuth.NewRegistry("https://api.example.com"), signer, "https://app.example.com")

	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/x", nil), "provider", "github"), uuid.New().String())
	rec := httptest.NewRecorder()
	h.Authorize(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("expected 503 when this provider has no client id/secret set, got %d", rec.Code)
	}
}

func TestConnectorHandler_Authorize_RedirectsToProviderWithSignedState(t *testing.T) {
	h, _ := newTestOAuthHandler(t)
	signer, _ := connOAuth.NewStateSigner("a-test-secret-that-is-at-least-32-chars-long")
	t.Setenv("CONNECTOR_GITHUB_CLIENT_ID", "test-id")
	t.Setenv("CONNECTOR_GITHUB_CLIENT_SECRET", "test-secret")
	h.SetOAuth(connOAuth.NewRegistry("https://api.example.com"), signer, "https://app.example.com")

	orgID := uuid.New()
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/x", nil), "provider", "github"), orgID.String())
	rec := httptest.NewRecorder()
	h.Authorize(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("expected a 302 redirect to GitHub's authorize page, got %d", rec.Code)
	}
	loc := rec.Header().Get("Location")
	if loc == "" {
		t.Fatal("expected a Location header")
	}
	if !strings.HasPrefix(loc, "https://github.com/login/oauth/authorize") {
		t.Errorf("Location = %q, expected a redirect to GitHub's authorize endpoint", loc)
	}
}

func TestConnectorHandler_Callback_InvalidStateRedirectsWithError(t *testing.T) {
	h, _ := newTestOAuthHandler(t)
	signer, _ := connOAuth.NewStateSigner("a-test-secret-that-is-at-least-32-chars-long")
	h.SetOAuth(connOAuth.NewRegistry("https://api.example.com"), signer, "https://app.example.com")

	req := withURLParam(httptest.NewRequest(http.MethodGet, "/x?code=abc&state=garbage", nil), "provider", "faketest")
	rec := httptest.NewRecorder()
	h.Callback(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("expected a redirect back to the app even on failure, got %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc == "" || !strings.Contains(loc, "oauth_error=invalid_state") {
		t.Errorf("Location = %q, expected an invalid_state error param", loc)
	}
}

func TestConnectorHandler_Callback_ProviderConsentDeclinedRedirectsWithError(t *testing.T) {
	h, _ := newTestOAuthHandler(t)
	signer, _ := connOAuth.NewStateSigner("a-test-secret-that-is-at-least-32-chars-long")
	h.SetOAuth(connOAuth.NewRegistry("https://api.example.com"), signer, "https://app.example.com")

	req := withURLParam(httptest.NewRequest(http.MethodGet, "/x?error=access_denied", nil), "provider", "faketest")
	rec := httptest.NewRecorder()
	h.Callback(rec, req)

	if rec.Code != http.StatusFound || !strings.Contains(rec.Header().Get("Location"), "oauth_error=access_denied") {
		t.Errorf("expected a redirect carrying the provider's error, got %d Location=%q", rec.Code, rec.Header().Get("Location"))
	}
}

// The actual core flow: a real (mocked) token exchange, run through the
// exact same validateCredential path manual entry uses, ending in a
// Connected connector with the exchanged token persisted as its credential.
func TestConnectorHandler_Callback_SuccessfulExchangeCreatesConnectedConnector(t *testing.T) {
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"exchanged-token","token_type":"bearer","refresh_token":"exchanged-refresh"}`))
	}))
	defer tokenServer.Close()

	repo := newFakeConnectorRepo()
	registry := application.NewConnectorRegistry()
	registry.Register(fakeOAuthProvider{})
	h := NewConnectorHandler(repo, nil, registry, nil, slog.Default())

	signer, _ := connOAuth.NewStateSigner("a-test-secret-that-is-at-least-32-chars-long")
	oauthRegistry := connOAuth.NewRegistryWithConfigOverrideForTest("faketest", tokenServer.URL)
	h.SetOAuth(oauthRegistry, signer, "https://app.example.com")

	orgID := uuid.New()
	state, err := signer.Sign(orgID, uuid.New(), "faketest")
	if err != nil {
		t.Fatalf("failed to sign test state: %v", err)
	}

	req := withURLParam(httptest.NewRequest(http.MethodGet, "/x?code=test-code&state="+state, nil), "provider", "faketest")
	rec := httptest.NewRecorder()
	h.Callback(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("expected a redirect on success, got %d: %s", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	if !strings.Contains(loc, "oauth_success=faketest") {
		t.Fatalf("Location = %q, expected an oauth_success redirect", loc)
	}

	connectors, _ := repo.ListConnectors(context.Background(), orgID.String())
	if len(connectors) != 1 {
		t.Fatalf("expected exactly 1 connector created, got %d", len(connectors))
	}
	if connectors[0].State != domain.StateConnected {
		t.Errorf("expected the connector to be Connected, got %q", connectors[0].State)
	}
	if len(repo.savedCredentials) != 1 || !strings.Contains(string(repo.savedCredentials[0].EncryptedPayload), "exchanged-token") {
		t.Errorf("expected the exchanged token to be persisted as the credential, got %+v", repo.savedCredentials)
	}
}
