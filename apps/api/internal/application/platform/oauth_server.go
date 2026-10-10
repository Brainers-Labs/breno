package platform

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// OAuth 2.1 authorization server for remote MCP clients (MCP authorization
// spec 2025-06-18). Claude.ai / Claude Desktop custom connectors and ChatGPT
// connectors discover it from the protected-resource metadata, register via
// RFC 7591, run authorization code + PKCE (S256) with a consent screen in the
// web app, and receive:
//
//   - an access token that is an ordinary sirmx_mcp_* row in
//     mcp_access_tokens (short TTL, linked to the grant), so the MCP
//     transport's VerifyToken — membership, erasure and workspace-deletion
//     checks included — works unchanged;
//   - a rotating refresh token (reuse of a rotated one revokes the grant).
//
// Codes, refresh tokens, client secrets and the consent nonce are stored as
// SHA-256 hashes only.

const (
	oauthClientIDPrefix     = "brn_client_"
	oauthClientSecretPrefix = "brn_secret_"
	oauthRefreshPrefix      = "brn_rt_"
	oauthCodePrefix         = "brn_code_"

	// Defaults; OAuthConfig can override them (tests shorten them).
	defaultOAuthAccessTTL  = time.Hour
	defaultOAuthRefreshTTL = 30 * 24 * time.Hour
	defaultOAuthCodeTTL    = 60 * time.Second
	defaultOAuthRequestTTL = 15 * time.Minute
)

// OAuthScopeDescriptions are the plain-language labels the consent screen and
// the management UI show for each scope.
var OAuthScopeDescriptions = map[string][2]string{
	"read":   {"Search and read your knowledge", "Find and open the items saved in this workspace."},
	"ask":    {"Ask questions", "Get answers grounded in your knowledge, with citations."},
	"export": {"Export", "Download portable bundles of your knowledge."},
	"write":  {"Add notes and links", "Save new notes and links into this workspace."},
}

// OAuthConfig is the deployment's public view of the authorization server.
type OAuthConfig struct {
	Issuer     string // API origin, e.g. https://api.breno.ai
	Resource   string // the MCP endpoint, Issuer + "/mcp"
	ConsentURL string // web consent page, FRONTEND_URL + "/oauth/consent"

	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	CodeTTL         time.Duration
	RequestTTL      time.Duration
}

// NewOAuthConfig derives the issuer, resource and consent URL from the API
// and web origins.
func NewOAuthConfig(apiBaseURL, frontendURL string) OAuthConfig {
	issuer := strings.TrimRight(strings.TrimSpace(apiBaseURL), "/")
	issuer = strings.TrimSuffix(issuer, "/api/v1")
	web := strings.TrimRight(strings.TrimSpace(frontendURL), "/")
	return OAuthConfig{
		Issuer:          issuer,
		Resource:        issuer + "/mcp",
		ConsentURL:      web + "/oauth/consent",
		AccessTokenTTL:  defaultOAuthAccessTTL,
		RefreshTokenTTL: defaultOAuthRefreshTTL,
		CodeTTL:         defaultOAuthCodeTTL,
		RequestTTL:      defaultOAuthRequestTTL,
	}
}

// ResourcePath is the path of the MCP resource ("/mcp"), used for the
// path-suffixed RFC 9728 metadata URL.
func (c OAuthConfig) ResourcePath() string {
	u, err := url.Parse(c.Resource)
	if err != nil || u.Path == "" {
		return "/mcp"
	}
	return u.Path
}

// ProtectedResourceMetadataURL is what a 401 from the MCP endpoint points at.
func (c OAuthConfig) ProtectedResourceMetadataURL() string {
	return c.Issuer + "/.well-known/oauth-protected-resource"
}

// OAuthError is an RFC 6749 §5.2 error.
type OAuthError struct {
	Code        string
	Description string
	Status      int
}

func (e *OAuthError) Error() string { return e.Code + ": " + e.Description }

func oauthErr(status int, code, desc string) *OAuthError {
	return &OAuthError{Code: code, Description: desc, Status: status}
}

var (
	// ErrOAuthRequestNotFound covers unknown, expired, completed and
	// claimed-by-someone-else consent requests alike.
	ErrOAuthRequestNotFound = errors.New("this authorization request is invalid or has expired")
	ErrOAuthBadNonce        = errors.New("consent check failed; reload the page and try again")
	ErrOAuthNoScopes        = errors.New("choose at least one permission to grant")
	ErrOAuthNotMember       = errors.New("you are not an active member of that workspace")
	ErrOAuthGrantNotFound   = errors.New("authorization not found")
)

// OAuthService implements the authorization server.
type OAuthService struct {
	pg  *postgres.Client
	cfg OAuthConfig
	log *slog.Logger
}

func NewOAuthService(pg *postgres.Client, cfg OAuthConfig) *OAuthService {
	if cfg.AccessTokenTTL <= 0 {
		cfg.AccessTokenTTL = defaultOAuthAccessTTL
	}
	if cfg.RefreshTokenTTL <= 0 {
		cfg.RefreshTokenTTL = defaultOAuthRefreshTTL
	}
	if cfg.CodeTTL <= 0 || cfg.CodeTTL > defaultOAuthCodeTTL {
		cfg.CodeTTL = defaultOAuthCodeTTL
	}
	if cfg.RequestTTL <= 0 {
		cfg.RequestTTL = defaultOAuthRequestTTL
	}
	return &OAuthService{pg: pg, cfg: cfg, log: slog.Default()}
}

func (s *OAuthService) Config() OAuthConfig { return s.cfg }

/* ---------------------------------------------------------------- metadata */

func supportedOAuthScopes() []string { return append([]string(nil), ValidMCPScopes...) }

// ProtectedResourceMetadata is the RFC 9728 document for the MCP endpoint.
func (s *OAuthService) ProtectedResourceMetadata() map[string]any {
	return map[string]any{
		"resource":                 s.cfg.Resource,
		"authorization_servers":    []string{s.cfg.Issuer},
		"scopes_supported":         supportedOAuthScopes(),
		"bearer_methods_supported": []string{"header"},
		"resource_name":            "Breno",
	}
}

// AuthorizationServerMetadata is the RFC 8414 document.
func (s *OAuthService) AuthorizationServerMetadata() map[string]any {
	return map[string]any{
		"issuer":                                         s.cfg.Issuer,
		"authorization_endpoint":                         s.cfg.Issuer + "/oauth/authorize",
		"token_endpoint":                                 s.cfg.Issuer + "/oauth/token",
		"registration_endpoint":                          s.cfg.Issuer + "/oauth/register",
		"revocation_endpoint":                            s.cfg.Issuer + "/oauth/revoke",
		"code_challenge_methods_supported":               []string{"S256"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query"},
		"token_endpoint_auth_methods_supported":          []string{"none", "client_secret_post", "client_secret_basic"},
		"revocation_endpoint_auth_methods_supported":     []string{"none", "client_secret_post", "client_secret_basic"},
		"scopes_supported":                               supportedOAuthScopes(),
		"authorization_response_iss_parameter_supported": true,
	}
}

/* ------------------------------------------------------------ helpers */

func randomToken(prefix string, n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(buf), nil
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func hashEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// NormalizeResource canonicalizes an RFC 8707 resource indicator for
// comparison: lowercase scheme and host, no trailing slash, no fragment.
func NormalizeResource(raw string) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return raw
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String()
}

func (s *OAuthService) resourceMatches(raw string) bool {
	return raw != "" && NormalizeResource(raw) == NormalizeResource(s.cfg.Resource)
}

// ParseOAuthScopes splits a space-separated scope string, keeps only the
// scopes Breno supports (deduplicated, in canonical order) and reports
// whether anything was requested at all.
func ParseOAuthScopes(scope string) []string {
	want := map[string]bool{}
	for _, sc := range strings.Fields(scope) {
		want[strings.ToLower(sc)] = true
	}
	out := make([]string, 0, len(want))
	for _, v := range ValidMCPScopes {
		if want[v] {
			out = append(out, v)
		}
	}
	return out
}

func subsetOf(sub, of []string) bool {
	set := map[string]bool{}
	for _, v := range of {
		set[v] = true
	}
	for _, v := range sub {
		if !set[v] {
			return false
		}
	}
	return true
}

var pkceRe = regexp.MustCompile(`^[A-Za-z0-9\-._~]{43,128}$`)

// VerifyPKCE checks an S256 code_verifier against its challenge.
func VerifyPKCE(verifier, challenge string) bool {
	if !pkceRe.MatchString(verifier) {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	return hashEqual(base64.RawURLEncoding.EncodeToString(sum[:]), challenge)
}

// ValidateRedirectURI enforces the registration policy: https anywhere
// (claude.ai, chatgpt.com, …), or http only on a loopback host for native and
// desktop clients. No fragments, no userinfo.
func ValidateRedirectURI(raw string) error {
	if raw == "" || len(raw) > 2000 {
		return errors.New("redirect URI is empty or too long")
	}
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() || u.Opaque != "" {
		return errors.New("redirect URI must be an absolute URL")
	}
	if u.Fragment != "" || strings.Contains(raw, "#") {
		return errors.New("redirect URI must not contain a fragment")
	}
	if u.User != nil {
		return errors.New("redirect URI must not contain credentials")
	}
	host := strings.ToLower(u.Hostname())
	switch strings.ToLower(u.Scheme) {
	case "https":
		if host == "" {
			return errors.New("redirect URI needs a host")
		}
		return nil
	case "http":
		if host == "localhost" || host == "127.0.0.1" || host == "::1" {
			return nil
		}
		return errors.New("http redirect URIs are only allowed on localhost / 127.0.0.1")
	default:
		return errors.New("redirect URIs must use https (or http on localhost)")
	}
}

func cleanClientName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	name = strings.Join(strings.Fields(name), " ")
	if r := []rune(name); len(r) > 100 {
		name = string(r[:100])
	}
	if name == "" {
		name = "MCP client"
	}
	return name
}

func redirectWith(base string, params map[string]string) string {
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	q := u.Query()
	for k, v := range params {
		if v != "" {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

/* ------------------------------------------------------ registration */

// ClientRegistrationRequest is the RFC 7591 request body (fields Breno uses).
type ClientRegistrationRequest struct {
	RedirectURIs            []string `json:"redirect_uris"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	ClientName              string   `json:"client_name"`
	ClientURI               string   `json:"client_uri"`
	Scope                   string   `json:"scope"`
	SoftwareID              string   `json:"software_id"`
	SoftwareVersion         string   `json:"software_version"`
}

// ClientRegistrationResponse is the RFC 7591 §3.2.1 response.
type ClientRegistrationResponse struct {
	ClientID                string   `json:"client_id"`
	ClientSecret            string   `json:"client_secret,omitempty"`
	ClientIDIssuedAt        int64    `json:"client_id_issued_at"`
	ClientSecretExpiresAt   *int64   `json:"client_secret_expires_at,omitempty"`
	RedirectURIs            []string `json:"redirect_uris"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	ClientName              string   `json:"client_name"`
	ClientURI               string   `json:"client_uri,omitempty"`
	Scope                   string   `json:"scope,omitempty"`
}

// RegisterClient validates and stores a dynamically registered client.
func (s *OAuthService) RegisterClient(ctx context.Context, req ClientRegistrationRequest) (*ClientRegistrationResponse, *OAuthError) {
	if len(req.RedirectURIs) == 0 {
		return nil, oauthErr(400, "invalid_redirect_uri", "at least one redirect_uri is required")
	}
	if len(req.RedirectURIs) > 10 {
		return nil, oauthErr(400, "invalid_redirect_uri", "at most 10 redirect_uris are allowed")
	}
	for _, ru := range req.RedirectURIs {
		if err := ValidateRedirectURI(ru); err != nil {
			return nil, oauthErr(400, "invalid_redirect_uri", err.Error())
		}
	}

	method := strings.TrimSpace(req.TokenEndpointAuthMethod)
	if method == "" {
		method = "client_secret_basic" // RFC 7591 §2 default
	}
	switch method {
	case "none", "client_secret_post", "client_secret_basic":
	default:
		return nil, oauthErr(400, "invalid_client_metadata", "unsupported token_endpoint_auth_method")
	}

	grantTypes := []string{"authorization_code", "refresh_token"}
	if len(req.GrantTypes) > 0 {
		hasCode := false
		for _, g := range req.GrantTypes {
			if g == "authorization_code" {
				hasCode = true
			}
		}
		if !hasCode {
			return nil, oauthErr(400, "invalid_client_metadata", "grant_types must include authorization_code")
		}
	}
	if len(req.ResponseTypes) > 0 {
		hasCode := false
		for _, r := range req.ResponseTypes {
			if r == "code" {
				hasCode = true
			}
		}
		if !hasCode {
			return nil, oauthErr(400, "invalid_client_metadata", "response_types must include code")
		}
	}
	clientURI := strings.TrimSpace(req.ClientURI)
	if clientURI != "" {
		if u, err := url.Parse(clientURI); err != nil || (u.Scheme != "https" && u.Scheme != "http") || len(clientURI) > 2000 {
			clientURI = ""
		}
	}
	scope := strings.Join(ParseOAuthScopes(req.Scope), " ")

	clientID, err := randomToken(oauthClientIDPrefix, 16)
	if err != nil {
		return nil, oauthErr(500, "server_error", "could not register client")
	}
	var secret string
	var secretHash *string
	if method != "none" {
		secret, err = randomToken(oauthClientSecretPrefix, 32)
		if err != nil {
			return nil, oauthErr(500, "server_error", "could not register client")
		}
		h := sha256Hex(secret)
		secretHash = &h
	}
	name := cleanClientName(req.ClientName)
	trunc := func(v string) string {
		if len(v) > 200 {
			return v[:200]
		}
		return v
	}

	var issued time.Time
	err = s.pg.Pool.QueryRow(ctx, `
		INSERT INTO oauth_clients (client_id, client_secret_hash, client_name, client_uri, redirect_uris,
		                           token_endpoint_auth_method, grant_types, response_types, scope, software_id, software_version)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, '{code}', NULLIF($8, ''), NULLIF($9, ''), NULLIF($10, ''))
		RETURNING created_at`,
		clientID, secretHash, name, clientURI, req.RedirectURIs, method, grantTypes, scope,
		trunc(req.SoftwareID), trunc(req.SoftwareVersion)).Scan(&issued)
	if err != nil {
		return nil, oauthErr(500, "server_error", "could not register client")
	}
	resp := &ClientRegistrationResponse{
		ClientID:                clientID,
		ClientSecret:            secret,
		ClientIDIssuedAt:        issued.Unix(),
		RedirectURIs:            req.RedirectURIs,
		TokenEndpointAuthMethod: method,
		GrantTypes:              grantTypes,
		ResponseTypes:           []string{"code"},
		ClientName:              name,
		ClientURI:               clientURI,
		Scope:                   scope,
	}
	if secret != "" {
		zero := int64(0) // never expires
		resp.ClientSecretExpiresAt = &zero
	}
	return resp, nil
}

type oauthClient struct {
	ID           uuid.UUID
	ClientID     string
	Name         string
	URI          string
	SecretHash   *string
	RedirectURIs []string
	AuthMethod   string
}

func (s *OAuthService) loadClient(ctx context.Context, clientID string) (*oauthClient, error) {
	if clientID == "" || len(clientID) > 200 {
		return nil, pgx.ErrNoRows
	}
	var c oauthClient
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT id, client_id, client_name, COALESCE(client_uri, ''), client_secret_hash, redirect_uris, token_endpoint_auth_method
		FROM oauth_clients WHERE client_id = $1`, clientID).
		Scan(&c.ID, &c.ClientID, &c.Name, &c.URI, &c.SecretHash, &c.RedirectURIs, &c.AuthMethod)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// authenticateClient checks the client credentials presented at the token and
// revocation endpoints. Public clients present only their client_id.
func (s *OAuthService) authenticateClient(ctx context.Context, clientID, secret string) (*oauthClient, *OAuthError) {
	c, err := s.loadClient(ctx, clientID)
	if err != nil {
		return nil, oauthErr(401, "invalid_client", "unknown client")
	}
	if c.SecretHash != nil {
		if secret == "" || !hashEqual(sha256Hex(secret), *c.SecretHash) {
			return nil, oauthErr(401, "invalid_client", "client authentication failed")
		}
	}
	return c, nil
}

/* ------------------------------------------------------- authorization */

// AuthorizeOutcome tells the HTTP layer what to do with /oauth/authorize:
// send the browser to the consent page, redirect an error back to the client,
// or (when the client or redirect_uri can't be trusted) show the error.
type AuthorizeOutcome struct {
	ConsentURL    string
	ErrorRedirect string
	DisplayError  *OAuthError
}

// StartAuthorization validates an authorization request and parks it for
// consent.
func (s *OAuthService) StartAuthorization(ctx context.Context, q url.Values) AuthorizeOutcome {
	client, err := s.loadClient(ctx, q.Get("client_id"))
	if err != nil {
		return AuthorizeOutcome{DisplayError: oauthErr(400, "invalid_client", "This app isn't registered with Breno. Remove and re-add the connector, then try again.")}
	}
	redirectURI := q.Get("redirect_uri")
	given := redirectURI != ""
	if !given {
		if len(client.RedirectURIs) != 1 {
			return AuthorizeOutcome{DisplayError: oauthErr(400, "invalid_request", "The app didn't say where to return to (redirect_uri missing).")}
		}
		redirectURI = client.RedirectURIs[0]
	} else {
		ok := false
		for _, r := range client.RedirectURIs {
			if r == redirectURI { // exact match only
				ok = true
				break
			}
		}
		if !ok {
			return AuthorizeOutcome{DisplayError: oauthErr(400, "invalid_request", "The app's return address (redirect_uri) doesn't match its registration.")}
		}
	}

	state := q.Get("state")
	fail := func(code, desc string) AuthorizeOutcome {
		return AuthorizeOutcome{ErrorRedirect: redirectWith(redirectURI, map[string]string{
			"error": code, "error_description": desc, "state": state, "iss": s.cfg.Issuer,
		})}
	}
	if len(state) > 2048 {
		return fail("invalid_request", "state is too long")
	}
	if q.Get("response_type") != "code" {
		return fail("unsupported_response_type", "only response_type=code is supported")
	}
	challenge := q.Get("code_challenge")
	if q.Get("code_challenge_method") != "S256" || !pkceRe.MatchString(challenge) {
		return fail("invalid_request", "PKCE with code_challenge_method=S256 is required")
	}
	resource := q.Get("resource")
	if resource == "" {
		return fail("invalid_request", "the resource parameter is required")
	}
	if !s.resourceMatches(resource) {
		return fail("invalid_target", "resource must be "+s.cfg.Resource)
	}
	scopes := ParseOAuthScopes(q.Get("scope"))
	if len(scopes) == 0 {
		// No (known) scope asked for: offer everything; the user narrows it
		// on the consent screen.
		scopes = supportedOAuthScopes()
	}

	handle, err := randomToken("", 32)
	if err != nil {
		return fail("server_error", "could not start authorization")
	}
	_, _ = s.pg.Pool.Exec(ctx, `DELETE FROM oauth_authorization_requests WHERE expires_at < NOW() - INTERVAL '1 day'`)
	_, err = s.pg.Pool.Exec(ctx, `
		INSERT INTO oauth_authorization_requests
		    (handle_hash, client_id, redirect_uri, redirect_uri_given, scopes, state, code_challenge, resource, expires_at)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7, $8, $9)`,
		sha256Hex(handle), client.ID, redirectURI, given, scopes, state, challenge,
		NormalizeResource(s.cfg.Resource), time.Now().Add(s.cfg.RequestTTL))
	if err != nil {
		return fail("server_error", "could not start authorization")
	}
	return AuthorizeOutcome{ConsentURL: redirectWith(s.cfg.ConsentURL, map[string]string{"request": handle})}
}

// ConsentScope / ConsentWorkspace / ConsentRequest are what the consent
// screen renders.
type ConsentScope struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

type ConsentWorkspace struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Role     string    `json:"role"`
	IsActive bool      `json:"is_active"`
}

type ConsentRequest struct {
	ClientName   string             `json:"client_name"`
	ClientURI    string             `json:"client_uri,omitempty"`
	RedirectURI  string             `json:"redirect_uri"`
	RedirectHost string             `json:"redirect_host"`
	Resource     string             `json:"resource"`
	Scopes       []ConsentScope     `json:"scopes"`
	Workspaces   []ConsentWorkspace `json:"workspaces"`
	Nonce        string             `json:"nonce"`
	ExpiresAt    time.Time          `json:"expires_at"`
}

func describeScopes(ids []string) []ConsentScope {
	out := make([]ConsentScope, 0, len(ids))
	for _, id := range ids {
		d, ok := OAuthScopeDescriptions[id]
		if !ok {
			d = [2]string{id, ""}
		}
		out = append(out, ConsentScope{ID: id, Label: d[0], Description: d[1]})
	}
	return out
}

// activeMemberPredicate is VerifyToken's access predicate, for queries that
// alias users u, organization_members om and organizations o.
const activeMemberPredicate = `u.deleted_at IS NULL AND u.status = 'active'
		  AND om.deleted_at IS NULL
		  AND o.deleted_at IS NULL AND o.deletion_scheduled_for IS NULL`

// GetConsentRequest claims a pending request for userID (the first signed-in
// viewer owns it) and mints a fresh nonce the decision must echo.
func (s *OAuthService) GetConsentRequest(ctx context.Context, handle string, userID uuid.UUID) (*ConsentRequest, error) {
	if handle == "" {
		return nil, ErrOAuthRequestNotFound
	}
	nonce, err := randomToken("", 24)
	if err != nil {
		return nil, err
	}
	var cr ConsentRequest
	var scopes []string
	err = s.pg.Pool.QueryRow(ctx, `
		UPDATE oauth_authorization_requests r
		SET user_id = $2, nonce_hash = $3
		FROM oauth_clients c
		WHERE r.handle_hash = $1 AND c.id = r.client_id
		  AND r.completed_at IS NULL AND r.expires_at > NOW()
		  AND (r.user_id IS NULL OR r.user_id = $2)
		RETURNING c.client_name, COALESCE(c.client_uri, ''), r.redirect_uri, r.scopes, r.resource, r.expires_at`,
		sha256Hex(handle), userID, sha256Hex(nonce)).
		Scan(&cr.ClientName, &cr.ClientURI, &cr.RedirectURI, &scopes, &cr.Resource, &cr.ExpiresAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrOAuthRequestNotFound
		}
		return nil, err
	}
	if u, err := url.Parse(cr.RedirectURI); err == nil {
		cr.RedirectHost = u.Host
	}
	cr.Scopes = describeScopes(scopes)
	cr.Nonce = nonce

	rows, err := s.pg.Pool.Query(ctx, `
		SELECT o.id, o.name, om.role, COALESCE(o.id = u.active_org_id, false)
		FROM organization_members om
		JOIN organizations o ON o.id = om.org_id
		JOIN users u ON u.id = om.user_id
		WHERE om.user_id = $1 AND `+activeMemberPredicate+`
		ORDER BY 4 DESC, o.name ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cr.Workspaces = make([]ConsentWorkspace, 0)
	for rows.Next() {
		var w ConsentWorkspace
		if err := rows.Scan(&w.ID, &w.Name, &w.Role, &w.IsActive); err != nil {
			return nil, err
		}
		cr.Workspaces = append(cr.Workspaces, w)
	}
	return &cr, rows.Err()
}

// ConsentDecision is the user's answer on the consent screen.
type ConsentDecision struct {
	Approve bool
	Nonce   string
	OrgID   uuid.UUID
	Scopes  []string // subset of the requested scopes; empty = all requested
}

// Decide records the user's approve/deny and returns where to send the
// browser: the client's redirect_uri with a one-time code, or with
// error=access_denied.
func (s *OAuthService) Decide(ctx context.Context, handle string, userID uuid.UUID, d ConsentDecision) (string, error) {
	if handle == "" {
		return "", ErrOAuthRequestNotFound
	}
	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	var (
		reqID                        uuid.UUID
		clientID                     uuid.UUID
		clientName                   string
		redirectURI, challenge, rsrc string
		state, nonceHash             *string
		requested                    []string
		redirectGiven                bool
	)
	err = tx.QueryRow(ctx, `
		SELECT r.id, r.client_id, c.client_name, r.redirect_uri, r.redirect_uri_given, r.code_challenge,
		       r.resource, r.state, r.nonce_hash, r.scopes
		FROM oauth_authorization_requests r JOIN oauth_clients c ON c.id = r.client_id
		WHERE r.handle_hash = $1 AND r.user_id = $2 AND r.completed_at IS NULL AND r.expires_at > NOW()
		FOR UPDATE OF r`, sha256Hex(handle), userID).
		Scan(&reqID, &clientID, &clientName, &redirectURI, &redirectGiven, &challenge, &rsrc, &state, &nonceHash, &requested)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrOAuthRequestNotFound
		}
		return "", err
	}
	if nonceHash == nil || d.Nonce == "" || !hashEqual(sha256Hex(d.Nonce), *nonceHash) {
		return "", ErrOAuthBadNonce
	}
	st := ""
	if state != nil {
		st = *state
	}

	if !d.Approve {
		if _, err := tx.Exec(ctx, `UPDATE oauth_authorization_requests SET completed_at = NOW() WHERE id = $1`, reqID); err != nil {
			return "", err
		}
		if err := tx.Commit(ctx); err != nil {
			return "", err
		}
		return redirectWith(redirectURI, map[string]string{
			"error": "access_denied", "error_description": "The user denied access.", "state": st, "iss": s.cfg.Issuer,
		}), nil
	}

	scopes := requested
	if len(d.Scopes) > 0 {
		scopes = ParseOAuthScopes(strings.Join(d.Scopes, " "))
		if len(scopes) == 0 || !subsetOf(scopes, requested) {
			return "", ErrOAuthNoScopes
		}
	}
	if len(scopes) == 0 {
		return "", ErrOAuthNoScopes
	}

	var member bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
		  SELECT 1 FROM organization_members om
		  JOIN users u ON u.id = om.user_id
		  JOIN organizations o ON o.id = om.org_id
		  WHERE om.org_id = $1 AND om.user_id = $2 AND `+activeMemberPredicate+`)`,
		d.OrgID, userID).Scan(&member); err != nil {
		return "", err
	}
	if !member {
		return "", ErrOAuthNotMember
	}

	var grantID uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO oauth_grants (client_id, org_id, user_id, scopes, resource)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`, clientID, d.OrgID, userID, scopes, rsrc).Scan(&grantID); err != nil {
		return "", err
	}
	code, err := randomToken(oauthCodePrefix, 32)
	if err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO oauth_authorization_codes (code_hash, grant_id, client_id, redirect_uri, redirect_uri_given, code_challenge, resource, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		sha256Hex(code), grantID, clientID, redirectURI, redirectGiven, challenge, rsrc, time.Now().Add(s.cfg.CodeTTL)); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE oauth_authorization_requests SET completed_at = NOW() WHERE id = $1`, reqID); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	s.audit(ctx, d.OrgID, userID, "oauth_grant.create", grantID, map[string]any{
		"client_name": clientName, "scopes": scopes, "redirect_uri": redirectURI,
	})
	return redirectWith(redirectURI, map[string]string{"code": code, "state": st, "iss": s.cfg.Issuer}), nil
}

/* --------------------------------------------------------------- tokens */

// TokenRequest is a parsed /oauth/token form.
type TokenRequest struct {
	GrantType          string
	ClientID           string
	ClientSecret       string
	Code               string
	RedirectURI        string
	RedirectURIPresent bool
	CodeVerifier       string
	RefreshToken       string
	Resource           string
	Scope              string
}

// TokenResponse is the RFC 6749 §5.1 success body.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token,omitempty"`
	Scope        string `json:"scope"`
}

// Token serves both grant types.
func (s *OAuthService) Token(ctx context.Context, req TokenRequest) (*TokenResponse, *OAuthError) {
	client, oe := s.authenticateClient(ctx, req.ClientID, req.ClientSecret)
	if oe != nil {
		return nil, oe
	}
	if req.Resource != "" && !s.resourceMatches(req.Resource) {
		return nil, oauthErr(400, "invalid_target", "resource must be "+s.cfg.Resource)
	}
	switch req.GrantType {
	case "authorization_code":
		return s.exchangeCode(ctx, client, req)
	case "refresh_token":
		return s.refresh(ctx, client, req)
	case "":
		return nil, oauthErr(400, "invalid_request", "grant_type is required")
	default:
		return nil, oauthErr(400, "unsupported_grant_type", "only authorization_code and refresh_token are supported")
	}
}

var errInvalidGrant = oauthErr(400, "invalid_grant", "the authorization code or refresh token is invalid, expired, or already used")

func (s *OAuthService) exchangeCode(ctx context.Context, client *oauthClient, req TokenRequest) (*TokenResponse, *OAuthError) {
	if req.Code == "" {
		return nil, oauthErr(400, "invalid_request", "code is required")
	}
	codeHash := sha256Hex(req.Code)
	var (
		grantID, codeClient          uuid.UUID
		redirectURI, challenge, rsrc string
		redirectGiven                bool
		expiresAt                    time.Time
		usedAt                       *time.Time
	)
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT grant_id, client_id, redirect_uri, redirect_uri_given, code_challenge, resource, expires_at, used_at
		FROM oauth_authorization_codes WHERE code_hash = $1`, codeHash).
		Scan(&grantID, &codeClient, &redirectURI, &redirectGiven, &challenge, &rsrc, &expiresAt, &usedAt)
	if err != nil {
		return nil, errInvalidGrant
	}
	if codeClient != client.ID {
		return nil, errInvalidGrant // not this client's code: don't let it burn the code
	}
	if usedAt != nil {
		// RFC 6749 §4.1.2: a replayed code revokes what it issued.
		s.revokeGrant(ctx, grantID, "authorization code reused")
		return nil, errInvalidGrant
	}

	burn := func(tx pgx.Tx) *OAuthError {
		ct, err := tx.Exec(ctx, `UPDATE oauth_authorization_codes SET used_at = NOW() WHERE code_hash = $1 AND used_at IS NULL`, codeHash)
		if err != nil {
			return oauthErr(500, "server_error", "could not issue tokens")
		}
		if ct.RowsAffected() == 0 {
			return errInvalidGrant
		}
		return nil
	}
	// Every check below fails AFTER burning the code: a code is single-use
	// whether or not the exchange succeeds.
	failBurn := func(e *OAuthError) (*TokenResponse, *OAuthError) {
		_, _ = s.pg.Pool.Exec(ctx, `UPDATE oauth_authorization_codes SET used_at = NOW() WHERE code_hash = $1 AND used_at IS NULL`, codeHash)
		return nil, e
	}
	if time.Now().After(expiresAt) {
		return failBurn(errInvalidGrant)
	}
	if req.RedirectURIPresent {
		if req.RedirectURI != redirectURI {
			return failBurn(oauthErr(400, "invalid_grant", "redirect_uri does not match the authorization request"))
		}
	} else if redirectGiven {
		return failBurn(oauthErr(400, "invalid_grant", "redirect_uri is required"))
	}
	if req.CodeVerifier == "" || !VerifyPKCE(req.CodeVerifier, challenge) {
		return failBurn(oauthErr(400, "invalid_grant", "PKCE verification failed"))
	}
	if req.Resource != "" && NormalizeResource(req.Resource) != NormalizeResource(rsrc) {
		return failBurn(oauthErr(400, "invalid_target", "resource does not match the authorization request"))
	}
	return s.issueTokens(ctx, client, grantID, nil, burn)
}

func (s *OAuthService) refresh(ctx context.Context, client *oauthClient, req TokenRequest) (*TokenResponse, *OAuthError) {
	if req.RefreshToken == "" {
		return nil, oauthErr(400, "invalid_request", "refresh_token is required")
	}
	var (
		rtID, grantID, grantClient uuid.UUID
		expiresAt                  time.Time
		usedAt, revokedAt          *time.Time
		grantScopes                []string
		rsrc                       string
	)
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT rt.id, rt.grant_id, rt.expires_at, rt.used_at, rt.revoked_at, g.client_id, g.scopes, g.resource
		FROM oauth_refresh_tokens rt JOIN oauth_grants g ON g.id = rt.grant_id
		WHERE rt.token_hash = $1`, sha256Hex(req.RefreshToken)).
		Scan(&rtID, &grantID, &expiresAt, &usedAt, &revokedAt, &grantClient, &grantScopes, &rsrc)
	if err != nil || grantClient != client.ID {
		return nil, errInvalidGrant
	}
	if usedAt != nil {
		// A rotated token came back: someone holds a copy. Kill the grant.
		s.revokeGrant(ctx, grantID, "refresh token reused")
		return nil, errInvalidGrant
	}
	if revokedAt != nil || time.Now().After(expiresAt) {
		return nil, errInvalidGrant
	}
	if req.Resource != "" && NormalizeResource(req.Resource) != NormalizeResource(rsrc) {
		return nil, oauthErr(400, "invalid_target", "resource does not match the grant")
	}
	var narrowed []string
	if strings.TrimSpace(req.Scope) != "" {
		narrowed = ParseOAuthScopes(req.Scope)
		if len(narrowed) == 0 || len(narrowed) != len(strings.Fields(req.Scope)) || !subsetOf(narrowed, grantScopes) {
			return nil, oauthErr(400, "invalid_scope", "requested scope exceeds the grant")
		}
	}
	burn := func(tx pgx.Tx) *OAuthError {
		ct, err := tx.Exec(ctx, `UPDATE oauth_refresh_tokens SET used_at = NOW() WHERE id = $1 AND used_at IS NULL AND revoked_at IS NULL`, rtID)
		if err != nil {
			return oauthErr(500, "server_error", "could not issue tokens")
		}
		if ct.RowsAffected() == 0 {
			return errInvalidGrant
		}
		return nil
	}
	resp, oe := s.issueTokens(ctx, client, grantID, narrowed, burn)
	if oe == errInvalidGrant {
		// Lost a race with a concurrent use of the same token: treat as reuse.
		var used bool
		_ = s.pg.Pool.QueryRow(ctx, `SELECT used_at IS NOT NULL FROM oauth_refresh_tokens WHERE id = $1`, rtID).Scan(&used)
		if used {
			s.revokeGrant(ctx, grantID, "refresh token reused")
		}
	}
	return resp, oe
}

// issueTokens mints an access token (an mcp_access_tokens row) and a fresh
// refresh token for an active grant, in one transaction with burn (which
// consumes the code or the previous refresh token).
func (s *OAuthService) issueTokens(ctx context.Context, client *oauthClient, grantID uuid.UUID, narrowed []string, burn func(pgx.Tx) *OAuthError) (*TokenResponse, *OAuthError) {
	serverErr := oauthErr(500, "server_error", "could not issue tokens")
	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return nil, serverErr
	}
	defer tx.Rollback(ctx)

	if oe := burn(tx); oe != nil {
		return nil, oe
	}
	var orgID, userID uuid.UUID
	var scopes []string
	err = tx.QueryRow(ctx, `
		SELECT g.org_id, g.user_id, g.scopes
		FROM oauth_grants g
		JOIN users u ON u.id = g.user_id
		JOIN organization_members om ON om.org_id = g.org_id AND om.user_id = g.user_id
		JOIN organizations o ON o.id = g.org_id
		WHERE g.id = $1 AND g.client_id = $2 AND g.revoked_at IS NULL AND `+activeMemberPredicate+`
		FOR UPDATE OF g`, grantID, client.ID).Scan(&orgID, &userID, &scopes)
	if err != nil {
		// Grant revoked, or the user lost access: the code/refresh token is
		// still consumed (commit the burn) but nothing is issued.
		_ = tx.Commit(ctx)
		return nil, errInvalidGrant
	}
	if narrowed != nil {
		scopes = narrowed
	}

	access, err := randomToken(mcpTokenPrefix, 32)
	if err != nil {
		return nil, serverErr
	}
	refresh, err := randomToken(oauthRefreshPrefix, 32)
	if err != nil {
		return nil, serverErr
	}
	now := time.Now()
	name := client.Name
	if r := []rune(name); len(r) > 100 {
		name = string(r[:100])
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO mcp_access_tokens (org_id, user_id, name, token_hash, scopes, expires_at, oauth_grant_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		orgID, userID, name, hashMCPToken(access), scopes, now.Add(s.cfg.AccessTokenTTL), grantID); err != nil {
		return nil, serverErr
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO oauth_refresh_tokens (grant_id, token_hash, expires_at) VALUES ($1, $2, $3)`,
		grantID, sha256Hex(refresh), now.Add(s.cfg.RefreshTokenTTL)); err != nil {
		return nil, serverErr
	}
	// Housekeeping: expired access tokens and spent refresh tokens of this
	// grant are dead weight after a day.
	_, _ = tx.Exec(ctx, `DELETE FROM mcp_access_tokens WHERE oauth_grant_id = $1 AND expires_at < NOW() - INTERVAL '1 day'`, grantID)
	_, _ = tx.Exec(ctx, `DELETE FROM oauth_refresh_tokens WHERE grant_id = $1 AND used_at < NOW() - INTERVAL '1 day'`, grantID)
	if _, err := tx.Exec(ctx, `UPDATE oauth_grants SET last_used_at = NOW() WHERE id = $1`, grantID); err != nil {
		return nil, serverErr
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, serverErr
	}
	return &TokenResponse{
		AccessToken:  access,
		TokenType:    "Bearer",
		ExpiresIn:    int64(s.cfg.AccessTokenTTL.Seconds()),
		RefreshToken: refresh,
		Scope:        strings.Join(scopes, " "),
	}, nil
}

// Revoke implements RFC 7009. Unknown tokens (or another client's) are a
// silent success; only bad client credentials fail.
func (s *OAuthService) Revoke(ctx context.Context, clientID, secret, token string) *OAuthError {
	client, oe := s.authenticateClient(ctx, clientID, secret)
	if oe != nil {
		return oe
	}
	if token == "" {
		return oauthErr(400, "invalid_request", "token is required")
	}
	if strings.HasPrefix(token, mcpTokenPrefix) {
		_, _ = s.pg.Pool.Exec(ctx, `
			UPDATE mcp_access_tokens t SET revoked_at = NOW()
			FROM oauth_grants g
			WHERE t.token_hash = $1 AND t.oauth_grant_id = g.id AND g.client_id = $2 AND t.revoked_at IS NULL`,
			hashMCPToken(token), client.ID)
		return nil
	}
	var grantID uuid.UUID
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT g.id FROM oauth_refresh_tokens rt JOIN oauth_grants g ON g.id = rt.grant_id
		WHERE rt.token_hash = $1 AND g.client_id = $2`, sha256Hex(token), client.ID).Scan(&grantID)
	if err == nil {
		s.revokeGrant(ctx, grantID, "revoked by client")
	}
	return nil
}

// revokeGrant kills a grant with its refresh tokens, unused codes and every
// access token minted from it, and audits it. Idempotent.
func (s *OAuthService) revokeGrant(ctx context.Context, grantID uuid.UUID, reason string) bool {
	var orgID, userID uuid.UUID
	var clientName string
	err := s.pg.Pool.QueryRow(ctx, `
		UPDATE oauth_grants g SET revoked_at = NOW(), revoke_reason = $2
		FROM oauth_clients c
		WHERE g.id = $1 AND c.id = g.client_id AND g.revoked_at IS NULL
		RETURNING g.org_id, g.user_id, c.client_name`, grantID, reason).Scan(&orgID, &userID, &clientName)
	revokedNow := err == nil
	_, _ = s.pg.Pool.Exec(ctx, `UPDATE oauth_refresh_tokens SET revoked_at = NOW() WHERE grant_id = $1 AND revoked_at IS NULL`, grantID)
	_, _ = s.pg.Pool.Exec(ctx, `UPDATE oauth_authorization_codes SET used_at = NOW() WHERE grant_id = $1 AND used_at IS NULL`, grantID)
	_, _ = s.pg.Pool.Exec(ctx, `UPDATE mcp_access_tokens SET revoked_at = NOW() WHERE oauth_grant_id = $1 AND revoked_at IS NULL`, grantID)
	if revokedNow {
		s.audit(ctx, orgID, userID, "oauth_grant.revoke", grantID, map[string]any{"client_name": clientName, "reason": reason})
	}
	return revokedNow
}

/* --------------------------------------------------------- management */

// OAuthGrant is the owner-facing view on Connect AI.
type OAuthGrant struct {
	ID            uuid.UUID  `json:"id"`
	ClientName    string     `json:"client_name"`
	ClientURI     string     `json:"client_uri,omitempty"`
	RedirectHost  string     `json:"redirect_host"`
	OrgID         uuid.UUID  `json:"org_id"`
	WorkspaceName string     `json:"workspace_name"`
	Scopes        []string   `json:"scopes"`
	CreatedAt     time.Time  `json:"created_at"`
	LastUsedAt    *time.Time `json:"last_used_at,omitempty"`
}

// ListGrants returns the user's live grants across their workspaces.
func (s *OAuthService) ListGrants(ctx context.Context, userID uuid.UUID) ([]OAuthGrant, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT g.id, c.client_name, COALESCE(c.client_uri, ''), c.redirect_uris[1], g.org_id, o.name, g.scopes, g.created_at,
		       GREATEST(g.last_used_at, (SELECT MAX(t.last_used_at) FROM mcp_access_tokens t WHERE t.oauth_grant_id = g.id))
		FROM oauth_grants g
		JOIN oauth_clients c ON c.id = g.client_id
		JOIN organizations o ON o.id = g.org_id
		JOIN organization_members om ON om.org_id = g.org_id AND om.user_id = g.user_id
		JOIN users u ON u.id = g.user_id
		WHERE g.user_id = $1 AND g.revoked_at IS NULL AND `+activeMemberPredicate+`
		ORDER BY g.created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]OAuthGrant, 0)
	for rows.Next() {
		var g OAuthGrant
		var redirect string
		if err := rows.Scan(&g.ID, &g.ClientName, &g.ClientURI, &redirect, &g.OrgID, &g.WorkspaceName, &g.Scopes, &g.CreatedAt, &g.LastUsedAt); err != nil {
			return nil, err
		}
		if u, err := url.Parse(redirect); err == nil {
			g.RedirectHost = u.Host
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// RevokeUserGrant revokes one of the user's own grants.
func (s *OAuthService) RevokeUserGrant(ctx context.Context, userID, grantID uuid.UUID) error {
	var owned bool
	if err := s.pg.Pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM oauth_grants WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL)`,
		grantID, userID).Scan(&owned); err != nil {
		return err
	}
	if !owned {
		return ErrOAuthGrantNotFound
	}
	s.revokeGrant(ctx, grantID, "revoked by user")
	return nil
}

func (s *OAuthService) audit(ctx context.Context, orgID, userID uuid.UUID, action string, grantID uuid.UUID, details map[string]any) {
	body, _ := json.Marshal(details)
	_, err := s.pg.Pool.Exec(postgres.ScopeToOrg(ctx, orgID), `
		INSERT INTO audit_logs (org_id, user_id, actor_name, action, resource_type, resource_id, outcome, after_state)
		VALUES ($1, $2, $3, $4, 'oauth_grant', $5, 'success', $6)`,
		orgID, userID, userID.String(), action, grantID.String(), body)
	if err != nil {
		s.log.Warn("oauth audit write failed", "action", action, "error", err)
	}
}
