package integration

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/infrastructure/database/postgres"
	dochttp "company-brain/api/internal/interfaces/http"
	"company-brain/api/internal/security"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	oauthTestIssuer   = "https://api.breno.test"
	oauthTestResource = "https://api.breno.test/mcp"
	oauthTestRedirect = "https://claude.ai/api/mcp/auth_callback"
)

type oauthFixture struct {
	pool            *pgxpool.Pool
	svc             *platform.OAuthService
	tokens          *platform.MCPTokenService
	router          http.Handler
	orgID, otherOrg uuid.UUID
	ownerID, userID uuid.UUID
}

func newOAuthFixture(t *testing.T) *oauthFixture {
	t.Helper()
	pool := testPool(t)
	ctx := context.Background()
	pg := &postgres.Client{Pool: pool}
	f := &oauthFixture{
		pool:     pool,
		svc:      platform.NewOAuthService(pg, platform.NewOAuthConfig(oauthTestIssuer, "https://app.breno.test")),
		tokens:   platform.NewMCPTokenService(pg),
		orgID:    uuid.New(),
		otherOrg: uuid.New(),
		ownerID:  uuid.New(),
		userID:   uuid.New(),
	}
	h := dochttp.NewOAuthHandler(f.svc)
	r := chi.NewRouter()
	r.Get("/.well-known/oauth-protected-resource", h.ProtectedResourceMetadata)
	r.Get("/.well-known/oauth-protected-resource/mcp", h.ProtectedResourceMetadata)
	r.Get("/.well-known/oauth-authorization-server", h.AuthorizationServerMetadata)
	r.Post("/oauth/register", h.Register)
	r.Get("/oauth/authorize", h.Authorize)
	r.Post("/oauth/token", h.Token)
	r.Post("/oauth/revoke", h.Revoke)
	f.router = r

	orgs := []uuid.UUID{f.orgID, f.otherOrg}
	users := []uuid.UUID{f.ownerID, f.userID}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM oauth_clients WHERE id IN (SELECT client_id FROM oauth_grants WHERE org_id = ANY($1))
			OR id IN (SELECT client_id FROM oauth_authorization_requests WHERE user_id = ANY($2))`, orgs, users)
		_, _ = pool.Exec(ctx, `DELETE FROM oauth_clients WHERE client_name LIKE 'OAuth IT %'`)
		_, _ = pool.Exec(ctx, `DELETE FROM mcp_access_tokens WHERE org_id = ANY($1)`, orgs)
		for _, org := range orgs {
			_, _ = pool.Exec(orgScope(org), `DELETE FROM audit_logs WHERE org_id = $1`, org)
		}
		_, _ = pool.Exec(ctx, `DELETE FROM organization_members WHERE org_id = ANY($1)`, orgs)
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = ANY($1)`, orgs)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, users)
	})
	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1, 'OAuth Org'), ($2, 'Other Org')`, f.orgID, f.otherOrg)
	for _, u := range users {
		mustExec(t, context.Background(), pool, `INSERT INTO users (id, email, name, status) VALUES ($1, $2, 'U', 'active')`, u, "oauth-"+u.String()[:8]+"@example.com")
	}
	mustExec(t, context.Background(), pool, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, 'owner'), ($1, $3, 'member'), ($4, $3, 'owner')`,
		f.orgID, f.ownerID, f.userID, f.otherOrg)
	return f
}

func (f *oauthFixture) do(t *testing.T, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

// register creates a client over HTTP and returns client_id (and secret).
func (f *oauthFixture) register(t *testing.T, method string) (string, string) {
	t.Helper()
	body := `{"client_name":"OAuth IT ` + method + `","redirect_uris":["` + oauthTestRedirect + `","http://localhost:6274/cb"],"token_endpoint_auth_method":"` + method + `","grant_types":["authorization_code","refresh_token"],"response_types":["code"]}`
	rec := f.do(t, httptest.NewRequest(http.MethodPost, "/oauth/register", strings.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out.ClientID, out.ClientSecret
}

func pkcePair(seed string) (string, string) {
	verifier := strings.Repeat("k", 40) + seed + "-verifier"
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

func (f *oauthFixture) authorizeURL(clientID, challenge, resource, redirect string) string {
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirect},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"state":                 {"st-123"},
		"scope":                 {"read ask"},
		"resource":              {resource},
	}
	return "/oauth/authorize?" + q.Encode()
}

// code runs authorize → consent → approve and returns the authorization code.
func (f *oauthFixture) code(t *testing.T, clientID, challenge string) string {
	t.Helper()
	rec := f.do(t, httptest.NewRequest(http.MethodGet, f.authorizeURL(clientID, challenge, oauthTestResource, oauthTestRedirect), nil))
	if rec.Code != http.StatusFound {
		t.Fatalf("authorize: %d %s", rec.Code, rec.Body.String())
	}
	loc, _ := url.Parse(rec.Header().Get("Location"))
	if !strings.HasPrefix(loc.String(), "https://app.breno.test/oauth/consent?") {
		t.Fatalf("authorize should send the browser to consent, got %s", loc)
	}
	handle := loc.Query().Get("request")
	ctx := context.Background()

	// A different user can't open (or hijack) someone else's request once claimed.
	cr, err := f.svc.GetConsentRequest(ctx, handle, f.userID)
	if err != nil {
		t.Fatalf("consent: %v", err)
	}
	if _, err := f.svc.GetConsentRequest(ctx, handle, f.ownerID); err != platform.ErrOAuthRequestNotFound {
		t.Fatalf("other user should not see the request, got %v", err)
	}
	if cr.RedirectHost != "claude.ai" || len(cr.Scopes) != 2 || len(cr.Workspaces) != 2 {
		t.Fatalf("consent view: %+v", cr)
	}
	// CSRF: a wrong nonce is refused.
	if _, err := f.svc.Decide(ctx, handle, f.userID, platform.ConsentDecision{Approve: true, Nonce: "forged", OrgID: f.orgID}); err != platform.ErrOAuthBadNonce {
		t.Fatalf("forged nonce: %v", err)
	}
	to, err := f.svc.Decide(ctx, handle, f.userID, platform.ConsentDecision{Approve: true, Nonce: cr.Nonce, OrgID: f.orgID})
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	back, _ := url.Parse(to)
	if !strings.HasPrefix(to, oauthTestRedirect+"?") || back.Query().Get("state") != "st-123" || back.Query().Get("iss") != oauthTestIssuer {
		t.Fatalf("redirect back: %s", to)
	}
	// The request is single-use.
	if _, err := f.svc.Decide(ctx, handle, f.userID, platform.ConsentDecision{Approve: true, Nonce: cr.Nonce, OrgID: f.orgID}); err != platform.ErrOAuthRequestNotFound {
		t.Fatalf("second decision: %v", err)
	}
	return back.Query().Get("code")
}

type tokenResult struct {
	status int
	Access string `json:"access_token"`
	Refres string `json:"refresh_token"`
	Scope  string `json:"scope"`
	Error  string `json:"error"`
}

func (f *oauthFixture) token(t *testing.T, form url.Values) tokenResult {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := f.do(t, req)
	var out tokenResult
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	out.status = rec.Code
	return out
}

func codeForm(clientID, code, verifier string) url.Values {
	return url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {clientID},
		"code":          {code},
		"redirect_uri":  {oauthTestRedirect},
		"code_verifier": {verifier},
		"resource":      {oauthTestResource},
	}
}

func refreshForm(clientID, rt string) url.Values {
	return url.Values{"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {rt}, "resource": {oauthTestResource}}
}

func TestOAuth_MetadataServed(t *testing.T) {
	f := newOAuthFixture(t)
	for _, p := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp"} {
		rec := f.do(t, httptest.NewRequest(http.MethodGet, p, nil))
		var doc map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &doc)
		if rec.Code != 200 || doc["resource"] != oauthTestResource {
			t.Fatalf("%s: %d %v", p, rec.Code, doc)
		}
	}
	rec := f.do(t, httptest.NewRequest(http.MethodGet, "/.well-known/oauth-authorization-server", nil))
	var as map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &as)
	if as["issuer"] != oauthTestIssuer || as["token_endpoint"] != oauthTestIssuer+"/oauth/token" {
		t.Fatalf("as metadata: %v", as)
	}
}

func TestOAuth_DynamicClientRegistration(t *testing.T) {
	f := newOAuthFixture(t)
	id, secret := f.register(t, "none")
	if !strings.HasPrefix(id, "brn_client_") || secret != "" {
		t.Fatalf("public client: id=%q secret=%q", id, secret)
	}
	id2, secret2 := f.register(t, "client_secret_post")
	if id2 == "" || secret2 == "" {
		t.Fatal("confidential client should get a secret")
	}
	var stored string
	if err := f.pool.QueryRow(context.Background(), `SELECT client_secret_hash FROM oauth_clients WHERE client_id = $1`, id2).Scan(&stored); err != nil || stored == secret2 {
		t.Fatalf("secret must be stored hashed (err=%v)", err)
	}
	for _, bad := range []string{
		`{"client_name":"OAuth IT bad","redirect_uris":["http://evil.example.com/cb"],"token_endpoint_auth_method":"none"}`,
		`{"client_name":"OAuth IT bad","redirect_uris":["ftp://x.example/cb"],"token_endpoint_auth_method":"none"}`,
		`{"client_name":"OAuth IT bad","redirect_uris":["https://claude.ai/cb"],"token_endpoint_auth_method":"private_key_jwt"}`,
	} {
		rec := f.do(t, httptest.NewRequest(http.MethodPost, "/oauth/register", strings.NewReader(bad)))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d", bad, rec.Code)
		}
	}
	// A confidential client must authenticate at the token endpoint.
	res := f.token(t, url.Values{"grant_type": {"authorization_code"}, "client_id": {id2}, "code": {"x"}})
	if res.status != http.StatusUnauthorized || res.Error != "invalid_client" {
		t.Fatalf("missing secret: %+v", res)
	}
}

func TestOAuth_AuthorizeValidation(t *testing.T) {
	f := newOAuthFixture(t)
	clientID, _ := f.register(t, "none")
	_, challenge := pkcePair("v")

	// Unregistered redirect: shown, never redirected.
	rec := f.do(t, httptest.NewRequest(http.MethodGet, f.authorizeURL(clientID, challenge, oauthTestResource, "https://evil.example.com/cb"), nil))
	if rec.Code != http.StatusBadRequest || rec.Header().Get("Location") != "" {
		t.Fatalf("bad redirect: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	// Wrong resource: error redirected back with state.
	rec = f.do(t, httptest.NewRequest(http.MethodGet, f.authorizeURL(clientID, challenge, "https://other.example/mcp", oauthTestRedirect), nil))
	loc, _ := url.Parse(rec.Header().Get("Location"))
	if rec.Code != http.StatusFound || loc.Query().Get("error") != "invalid_target" || loc.Query().Get("state") != "st-123" {
		t.Fatalf("wrong resource: %d %s", rec.Code, loc)
	}
	// Missing resource / missing PKCE.
	for _, drop := range []string{"resource", "code_challenge"} {
		u, _ := url.Parse(f.authorizeURL(clientID, challenge, oauthTestResource, oauthTestRedirect))
		q := u.Query()
		q.Del(drop)
		rec = f.do(t, httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+q.Encode(), nil))
		loc, _ = url.Parse(rec.Header().Get("Location"))
		if loc.Query().Get("error") != "invalid_request" {
			t.Fatalf("missing %s: %s", drop, loc)
		}
	}
}

func TestOAuth_CodeFlowWithPKCE(t *testing.T) {
	f := newOAuthFixture(t)
	clientID, _ := f.register(t, "none")
	verifier, challenge := pkcePair("a")

	// Wrong verifier is rejected, and the code is then burned for good.
	code := f.code(t, clientID, challenge)
	if res := f.token(t, codeForm(clientID, code, verifier+"x")); res.status != 400 || res.Error != "invalid_grant" {
		t.Fatalf("wrong verifier: %+v", res)
	}
	if res := f.token(t, codeForm(clientID, code, verifier)); res.Error != "invalid_grant" {
		t.Fatalf("burned code should not redeem: %+v", res)
	}

	// Wrong redirect_uri.
	code = f.code(t, clientID, challenge)
	form := codeForm(clientID, code, verifier)
	form.Set("redirect_uri", "http://localhost:6274/cb")
	if res := f.token(t, form); res.Error != "invalid_grant" {
		t.Fatalf("wrong redirect: %+v", res)
	}

	// Wrong resource.
	code = f.code(t, clientID, challenge)
	form = codeForm(clientID, code, verifier)
	form.Set("resource", "https://other.example/mcp")
	if res := f.token(t, form); res.Error != "invalid_target" {
		t.Fatalf("wrong resource: %+v", res)
	}

	// Another client can't redeem this client's code.
	other, _ := f.register(t, "none")
	code = f.code(t, clientID, challenge)
	if res := f.token(t, codeForm(other, code, verifier)); res.Error != "invalid_grant" {
		t.Fatalf("cross-client code: %+v", res)
	}

	// Success: the access token is an ordinary MCP token with the right identity.
	res := f.token(t, codeForm(clientID, code, verifier))
	if res.status != 200 || !strings.HasPrefix(res.Access, "sirmx_mcp_") || res.Refres == "" || res.Scope != "read ask" {
		t.Fatalf("exchange: %+v", res)
	}
	id, err := f.tokens.VerifyToken(context.Background(), res.Access)
	if err != nil || id.OrgID != f.orgID || id.UserID != f.userID || strings.Join(id.Scopes, " ") != "read ask" {
		t.Fatalf("VerifyToken: %+v %v", id, err)
	}
	// It doesn't clutter the manual token list.
	if list, _ := f.tokens.ListTokens(context.Background(), f.orgID, f.userID); len(list) != 0 {
		t.Fatalf("OAuth tokens leaked into the manual list: %+v", list)
	}

	// Code reuse is rejected and revokes what the code issued.
	if again := f.token(t, codeForm(clientID, code, verifier)); again.Error != "invalid_grant" {
		t.Fatalf("code reuse: %+v", again)
	}
	if _, err := f.tokens.VerifyToken(context.Background(), res.Access); err == nil {
		t.Fatal("tokens from a replayed code must be revoked")
	}
	var audits int
	_ = f.pool.QueryRow(orgScope(f.orgID), `SELECT COUNT(*) FROM audit_logs WHERE org_id = $1 AND resource_type = 'oauth_grant'`, f.orgID).Scan(&audits)
	if audits < 2 {
		t.Fatalf("expected grant create + revoke audit rows, got %d", audits)
	}
}

func TestOAuth_RefreshRotationAndReuse(t *testing.T) {
	f := newOAuthFixture(t)
	clientID, _ := f.register(t, "none")
	verifier, challenge := pkcePair("r")
	first := f.token(t, codeForm(clientID, f.code(t, clientID, challenge), verifier))
	if first.status != 200 {
		t.Fatalf("exchange: %+v", first)
	}

	second := f.token(t, refreshForm(clientID, first.Refres))
	if second.status != 200 || second.Refres == first.Refres || second.Access == first.Access {
		t.Fatalf("rotation: %+v", second)
	}
	// Down-scoping on refresh is allowed; widening is not.
	narrowForm := refreshForm(clientID, second.Refres)
	narrowForm.Set("scope", "read export")
	if r := f.token(t, narrowForm); r.Error != "invalid_scope" {
		t.Fatalf("widening scope: %+v", r)
	}
	if _, err := f.tokens.VerifyToken(context.Background(), second.Access); err != nil {
		t.Fatalf("rotated access token should verify: %v", err)
	}

	// Replaying the rotated refresh token revokes the whole grant.
	if r := f.token(t, refreshForm(clientID, first.Refres)); r.Error != "invalid_grant" {
		t.Fatalf("reuse: %+v", r)
	}
	if r := f.token(t, refreshForm(clientID, second.Refres)); r.Error != "invalid_grant" {
		t.Fatalf("grant should be dead after reuse: %+v", r)
	}
	if _, err := f.tokens.VerifyToken(context.Background(), second.Access); err == nil {
		t.Fatal("access tokens should die with the grant")
	}
}

func TestOAuth_Revocation(t *testing.T) {
	f := newOAuthFixture(t)
	clientID, _ := f.register(t, "none")
	verifier, challenge := pkcePair("x")
	res := f.token(t, codeForm(clientID, f.code(t, clientID, challenge), verifier))

	revoke := func(tok string) int {
		req := httptest.NewRequest(http.MethodPost, "/oauth/revoke", strings.NewReader(url.Values{"client_id": {clientID}, "token": {tok}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return f.do(t, req).Code
	}
	// Unknown tokens are a silent 200 (RFC 7009).
	if c := revoke("not-a-token"); c != 200 {
		t.Fatalf("unknown token: %d", c)
	}
	if c := revoke(res.Refres); c != 200 {
		t.Fatalf("revoke: %d", c)
	}
	if r := f.token(t, refreshForm(clientID, res.Refres)); r.Error != "invalid_grant" {
		t.Fatalf("refresh after revoke: %+v", r)
	}
	if _, err := f.tokens.VerifyToken(context.Background(), res.Access); err == nil {
		t.Fatal("access token should be revoked with its grant")
	}

	// The user can list and revoke from Connect AI.
	res = f.token(t, codeForm(clientID, f.code(t, clientID, challenge), verifier))
	grants, err := f.svc.ListGrants(context.Background(), f.userID)
	if err != nil || len(grants) != 1 || grants[0].WorkspaceName != "OAuth Org" || grants[0].RedirectHost != "claude.ai" {
		t.Fatalf("grants: %+v %v", grants, err)
	}
	if err := f.svc.RevokeUserGrant(context.Background(), f.ownerID, grants[0].ID); err != platform.ErrOAuthGrantNotFound {
		t.Fatalf("another user must not revoke it: %v", err)
	}
	if err := f.svc.RevokeUserGrant(context.Background(), f.userID, grants[0].ID); err != nil {
		t.Fatalf("revoke grant: %v", err)
	}
	if _, err := f.tokens.VerifyToken(context.Background(), res.Access); err == nil {
		t.Fatal("access token should die with a user-revoked grant")
	}
}

func TestOAuth_TokensDieWithMembership(t *testing.T) {
	f := newOAuthFixture(t)
	clientID, _ := f.register(t, "none")
	verifier, challenge := pkcePair("m")
	res := f.token(t, codeForm(clientID, f.code(t, clientID, challenge), verifier))
	if _, err := f.tokens.VerifyToken(context.Background(), res.Access); err != nil {
		t.Fatalf("verify: %v", err)
	}

	users := platform.NewUserService(&postgres.Client{Pool: f.pool}, security.NewPasswordHasher())
	if err := users.DeleteUser(context.Background(), f.userID, f.orgID, f.ownerID); err != nil {
		t.Fatalf("remove member: %v", err)
	}
	if _, err := f.tokens.VerifyToken(context.Background(), res.Access); err != platform.ErrMCPTokenInvalid {
		t.Fatalf("access token after removal: %v", err)
	}
	if r := f.token(t, refreshForm(clientID, res.Refres)); r.Error != "invalid_grant" {
		t.Fatalf("refresh after removal: %+v", r)
	}
	// Restoring the membership does not revive the grant.
	mustExec(t, context.Background(), f.pool, `UPDATE organization_members SET deleted_at = NULL WHERE org_id = $1 AND user_id = $2`, f.orgID, f.userID)
	if r := f.token(t, refreshForm(clientID, res.Refres)); r.Error != "invalid_grant" {
		t.Fatalf("refresh after restore: %+v", r)
	}
	if grants, _ := f.svc.ListGrants(context.Background(), f.userID); len(grants) != 0 {
		t.Fatalf("grant should be revoked: %+v", grants)
	}
}

func TestOAuth_DenyAndWorkspaceChecks(t *testing.T) {
	f := newOAuthFixture(t)
	clientID, _ := f.register(t, "none")
	_, challenge := pkcePair("d")
	ctx := context.Background()

	start := func() (string, *platform.ConsentRequest) {
		rec := f.do(t, httptest.NewRequest(http.MethodGet, f.authorizeURL(clientID, challenge, oauthTestResource, oauthTestRedirect), nil))
		loc, _ := url.Parse(rec.Header().Get("Location"))
		h := loc.Query().Get("request")
		cr, err := f.svc.GetConsentRequest(ctx, h, f.ownerID)
		if err != nil {
			t.Fatalf("consent: %v", err)
		}
		return h, cr
	}

	h, cr := start()
	to, err := f.svc.Decide(ctx, h, f.ownerID, platform.ConsentDecision{Approve: false, Nonce: cr.Nonce})
	back, _ := url.Parse(to)
	if err != nil || back.Query().Get("error") != "access_denied" || back.Query().Get("code") != "" {
		t.Fatalf("deny: %s %v", to, err)
	}

	// The owner isn't a member of otherOrg; scopes can only be narrowed.
	h, cr = start()
	if _, err := f.svc.Decide(ctx, h, f.ownerID, platform.ConsentDecision{Approve: true, Nonce: cr.Nonce, OrgID: f.otherOrg}); err != platform.ErrOAuthNotMember {
		t.Fatalf("foreign workspace: %v", err)
	}
	if _, err := f.svc.Decide(ctx, h, f.ownerID, platform.ConsentDecision{Approve: true, Nonce: cr.Nonce, OrgID: f.orgID, Scopes: []string{"export"}}); err != platform.ErrOAuthNoScopes {
		t.Fatalf("widened scopes: %v", err)
	}
	to, err = f.svc.Decide(ctx, h, f.ownerID, platform.ConsentDecision{Approve: true, Nonce: cr.Nonce, OrgID: f.orgID, Scopes: []string{"read"}})
	if err != nil {
		t.Fatalf("narrowed approve: %v", err)
	}
	back, _ = url.Parse(to)
	verifier, _ := pkcePair("d")
	res := f.token(t, codeForm(clientID, back.Query().Get("code"), verifier))
	if res.Scope != "read" {
		t.Fatalf("narrowed grant scope: %+v", res)
	}
}
