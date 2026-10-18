package interfaces

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/connector/application"
	"company-brain/api/internal/connector/domain"
	connOAuth "company-brain/api/internal/connector/oauth"
	"github.com/google/uuid"
)

const testOAuthSecret = "a-test-secret-that-is-at-least-32-chars-long"

// seedConnector inserts a connector row straight into the fake repo.
func seedConnector(t *testing.T, repo *fakeConnectorRepo, orgID, id, providerName string, state domain.ConnectorState) {
	t.Helper()
	now := time.Now()
	c := &domain.Connector{
		ID:           id,
		OrgID:        orgID,
		Name:         providerName,
		ProviderName: providerName,
		State:        state,
		SyncPolicy:   domain.SyncPolicyEveryHour,
		Enabled:      true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := repo.CreateConnector(context.Background(), c); err != nil {
		t.Fatalf("failed to seed connector: %v", err)
	}
}

// stateFromRedirect pulls the signed state query parameter out of a redirect.
func stateFromRedirect(t *testing.T, location string) string {
	t.Helper()
	u, err := url.Parse(location)
	if err != nil {
		t.Fatalf("failed to parse redirect Location %q: %v", location, err)
	}
	state := u.Query().Get("state")
	if state == "" {
		t.Fatalf("redirect Location %q carried no state", location)
	}
	return state
}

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

	req := withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/connectors/oauth/salesforce/authorize", nil), "provider", "salesforce")
	rec := httptest.NewRecorder()
	h.Authorize(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestConnectorHandler_Authorize_NotConfiguredWithoutOAuthSetup(t *testing.T) {
	h, _ := newTestOAuthHandler(t) // SetOAuth never called
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/x", nil), "provider", "salesforce"), uuid.New().String())
	rec := httptest.NewRecorder()
	h.Authorize(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("expected 503 when OAuth isn't wired at all, got %d", rec.Code)
	}
}

func TestConnectorHandler_Authorize_NotConfiguredForThisProvider(t *testing.T) {
	h, _ := newTestOAuthHandler(t)
	signer, _ := connOAuth.NewStateSigner("a-test-secret-that-is-at-least-32-chars-long")
	t.Setenv("CONNECTOR_SALESFORCE_CLIENT_ID", "")
	t.Setenv("CONNECTOR_SALESFORCE_CLIENT_SECRET", "")
	h.SetOAuth(connOAuth.NewRegistry("https://api.example.com"), signer, "https://app.example.com")

	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/x", nil), "provider", "salesforce"), uuid.New().String())
	rec := httptest.NewRecorder()
	h.Authorize(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("expected 503 when this provider has no client id/secret set, got %d", rec.Code)
	}
}

func TestConnectorHandler_Authorize_RedirectsToProviderWithSignedState(t *testing.T) {
	h, _ := newTestOAuthHandler(t)
	signer, _ := connOAuth.NewStateSigner("a-test-secret-that-is-at-least-32-chars-long")
	t.Setenv("CONNECTOR_SALESFORCE_CLIENT_ID", "test-id")
	t.Setenv("CONNECTOR_SALESFORCE_CLIENT_SECRET", "test-secret")
	h.SetOAuth(connOAuth.NewRegistry("https://api.example.com"), signer, "https://app.example.com")

	orgID := uuid.New()
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/x", nil), "provider", "salesforce"), orgID.String())
	rec := httptest.NewRecorder()
	h.Authorize(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("expected a 302 redirect to GitHub's authorize page, got %d", rec.Code)
	}
	loc := rec.Header().Get("Location")
	if loc == "" {
		t.Fatal("expected a Location header")
	}
	if !strings.HasPrefix(loc, "https://login.salesforce.com/services/oauth2/authorize") {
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
	state, err := signer.Sign(orgID, uuid.New(), "faketest", uuid.Nil)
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

// newCallbackHarness wires a handler with the fake provider and a local token
// endpoint so Callback runs its real code-exchange path with no live network
// call. The returned func closes the token server.
func newCallbackHarness(t *testing.T) (*ConnectorHandler, *fakeConnectorRepo, *connOAuth.StateSigner, func()) {
	t.Helper()
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"exchanged-token","token_type":"bearer","refresh_token":"exchanged-refresh"}`))
	}))
	repo := newFakeConnectorRepo()
	registry := application.NewConnectorRegistry()
	registry.Register(fakeOAuthProvider{})
	h := NewConnectorHandler(repo, nil, registry, nil, slog.Default())
	signer, err := connOAuth.NewStateSigner(testOAuthSecret)
	if err != nil {
		tokenServer.Close()
		t.Fatalf("failed to build state signer: %v", err)
	}
	h.SetOAuth(connOAuth.NewRegistryWithConfigOverrideForTest("faketest", tokenServer.URL), signer, "https://app.example.com")
	return h, repo, signer, tokenServer.Close
}

func withGitHubOAuth(t *testing.T, h *ConnectorHandler, signer *connOAuth.StateSigner) {
	t.Helper()
	t.Setenv("CONNECTOR_SALESFORCE_CLIENT_ID", "test-id")
	t.Setenv("CONNECTOR_SALESFORCE_CLIENT_SECRET", "test-secret")
	h.SetOAuth(connOAuth.NewRegistry("https://api.example.com"), signer, "https://app.example.com")
}

// A reconnect must name the row it is rebinding, in the signed state, so the
// callback does not have to guess between connections sharing a provider.
func TestConnectorHandler_Authorize_SignsConnectorIDForReconnect(t *testing.T) {
	h, repo := newTestOAuthHandler(t)
	signer, _ := connOAuth.NewStateSigner(testOAuthSecret)
	withGitHubOAuth(t, h, signer)

	orgID := uuid.New()
	connectorID := uuid.NewString()
	seedConnector(t, repo, orgID.String(), connectorID, "salesforce", domain.StateDisconnected)

	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/x?connector_id="+connectorID, nil), "provider", "salesforce"), orgID.String())
	rec := httptest.NewRecorder()
	h.Authorize(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("expected a 302 redirect to the provider, got %d: %s", rec.Code, rec.Body.String())
	}
	gotOrg, _, gotProvider, gotConnector, err := signer.Verify(stateFromRedirect(t, rec.Header().Get("Location")))
	if err != nil {
		t.Fatalf("failed to verify the signed state: %v", err)
	}
	if gotOrg != orgID || gotProvider != "salesforce" {
		t.Errorf("got org=%s provider=%s, want org=%s provider=salesforce", gotOrg, gotProvider, orgID)
	}
	if gotConnector.String() != connectorID {
		t.Errorf("signed connector_id = %s, want %s", gotConnector, connectorID)
	}
}

// A connector id that does not resolve inside the caller's org is never
// signed — the flow falls back to the legacy (org, provider) match instead.
func TestConnectorHandler_Authorize_DropsConnectorIDFromAnotherOrg(t *testing.T) {
	h, repo := newTestOAuthHandler(t)
	signer, _ := connOAuth.NewStateSigner(testOAuthSecret)
	withGitHubOAuth(t, h, signer)

	callerOrg := uuid.New()
	foreignOrg := uuid.New()
	foreignID := uuid.NewString()
	seedConnector(t, repo, foreignOrg.String(), foreignID, "salesforce", domain.StateDisconnected)

	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/x?connector_id="+foreignID, nil), "provider", "salesforce"), callerOrg.String())
	rec := httptest.NewRecorder()
	h.Authorize(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("expected a 302 redirect, got %d: %s", rec.Code, rec.Body.String())
	}
	_, _, _, gotConnector, err := signer.Verify(stateFromRedirect(t, rec.Header().Get("Location")))
	if err != nil {
		t.Fatalf("failed to verify the signed state: %v", err)
	}
	if gotConnector != uuid.Nil {
		t.Errorf("expected a foreign connector id to be dropped from the state, got %s", gotConnector)
	}
}

func TestConnectorHandler_Authorize_RejectsMalformedConnectorID(t *testing.T) {
	h, _ := newTestOAuthHandler(t)
	signer, _ := connOAuth.NewStateSigner(testOAuthSecret)
	withGitHubOAuth(t, h, signer)

	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/x?connector_id=not-a-uuid", nil), "provider", "salesforce"), uuid.New().String())
	rec := httptest.NewRecorder()
	h.Authorize(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a malformed connector_id, got %d: %s", rec.Code, rec.Body.String())
	}
}

// Two connectors share a provider (the Microsoft family, or two Google
// Drives). A reconnect state naming the second must rebind the second — not
// fuzzy-match whichever row comes back first, and not create a duplicate
// beside the one being fixed.
func TestConnectorHandler_Callback_RebindsNamedConnectorWhenProviderIsShared(t *testing.T) {
	h, repo, signer, closeServer := newCallbackHarness(t)
	defer closeServer()

	orgID := uuid.New()
	firstID := uuid.NewString()
	secondID := uuid.NewString()
	seedConnector(t, repo, orgID.String(), firstID, "faketest", domain.StateDisconnected)
	seedConnector(t, repo, orgID.String(), secondID, "faketest", domain.StateDisconnected)

	state, err := signer.Sign(orgID, uuid.New(), "faketest", uuid.MustParse(secondID))
	if err != nil {
		t.Fatalf("failed to sign test state: %v", err)
	}
	req := withURLParam(httptest.NewRequest(http.MethodGet, "/x?code=test-code&state="+state, nil), "provider", "faketest")
	rec := httptest.NewRecorder()
	h.Callback(rec, req)

	if rec.Code != http.StatusFound || !strings.Contains(rec.Header().Get("Location"), "oauth_success=faketest") {
		t.Fatalf("expected an oauth_success redirect, got %d: %s", rec.Code, rec.Header().Get("Location"))
	}

	connectors, _ := repo.ListConnectors(context.Background(), orgID.String())
	if len(connectors) != 2 {
		t.Fatalf("expected no duplicate connector to be created, got %d connectors", len(connectors))
	}
	if len(repo.savedCredentials) != 1 || repo.savedCredentials[0].ConnectorID != secondID {
		t.Fatalf("expected the credential to be saved against the named connector %s, got %+v", secondID, repo.savedCredentials)
	}
	named, _ := repo.GetConnector(context.Background(), orgID.String(), secondID)
	if named.State != domain.StateConnected {
		t.Errorf("expected the named connector to be Connected, got %q", named.State)
	}
	untouched, _ := repo.GetConnector(context.Background(), orgID.String(), firstID)
	if untouched.State != domain.StateDisconnected {
		t.Errorf("expected the other same-provider connector to be left Disconnected, got %q", untouched.State)
	}
}

// Defence in depth: even though the state is signed, an id that resolves
// outside the caller's org must never be rebound. GetConnector is org-scoped,
// so the callback falls back to the caller's own (org, provider) row.
func TestConnectorHandler_Callback_IgnoresConnectorIDFromAnotherOrg(t *testing.T) {
	h, repo, signer, closeServer := newCallbackHarness(t)
	defer closeServer()

	callerOrg := uuid.New()
	foreignOrg := uuid.New()
	ownID := uuid.NewString()
	foreignID := uuid.NewString()
	seedConnector(t, repo, callerOrg.String(), ownID, "faketest", domain.StateDisconnected)
	seedConnector(t, repo, foreignOrg.String(), foreignID, "faketest", domain.StateDisconnected)

	state, err := signer.Sign(callerOrg, uuid.New(), "faketest", uuid.MustParse(foreignID))
	if err != nil {
		t.Fatalf("failed to sign test state: %v", err)
	}
	req := withURLParam(httptest.NewRequest(http.MethodGet, "/x?code=test-code&state="+state, nil), "provider", "faketest")
	rec := httptest.NewRecorder()
	h.Callback(rec, req)

	if rec.Code != http.StatusFound || !strings.Contains(rec.Header().Get("Location"), "oauth_success=faketest") {
		t.Fatalf("expected an oauth_success redirect, got %d: %s", rec.Code, rec.Header().Get("Location"))
	}
	if len(repo.savedCredentials) != 1 || repo.savedCredentials[0].ConnectorID != ownID {
		t.Fatalf("expected the caller's own connector %s to be rebound, got %+v", ownID, repo.savedCredentials)
	}
	foreign, _ := repo.GetConnector(context.Background(), foreignOrg.String(), foreignID)
	if foreign.State != domain.StateDisconnected {
		t.Errorf("expected the other org's connector to be left untouched, got state %q", foreign.State)
	}
	own, _ := repo.GetConnector(context.Background(), callerOrg.String(), ownID)
	if own.State != domain.StateConnected {
		t.Errorf("expected the caller's own connector to be Connected, got %q", own.State)
	}
}
