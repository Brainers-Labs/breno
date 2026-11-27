package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

// APITokenPrefix marks a personal access token (the same tokens the external
// MCP endpoint accepts, minted from Settings → Connect AI).
const APITokenPrefix = "sirmx_mcp_" // #nosec G101 -- token marker prefix, not a credential

// Token scopes. A token carries one or more; each public route needs one.
const (
	ScopeRead   = "read"   // list/read documents, retrieval search, list sources
	ScopeAsk    = "ask"    // grounded answers with citations
	ScopeExport = "export" // portable knowledge bundles
	ScopeWrite  = "write"  // upload, capture links, edit the token owner's own notes
)

// PublicRoute is one REST operation a personal access token may call.
type PublicRoute struct {
	Method  string
	Pattern string // full path under /api/v1, chi-style {param} segments
	Scope   string
}

// PublicAPIRoutes is the public REST API: the only routes that accept a
// personal access token. Every other route refuses tokens with 403, so a
// leaked token can read and add knowledge but never administer the
// workspace. The OpenAPI spec documents exactly this set (drift-tested in
// internal/apidocs).
var PublicAPIRoutes = []PublicRoute{
	{http.MethodGet, "/api/v1/documents", ScopeRead},
	{http.MethodGet, "/api/v1/documents/cards", ScopeRead},
	{http.MethodGet, "/api/v1/documents/{id}", ScopeRead},
	{http.MethodGet, "/api/v1/documents/{id}/text", ScopeRead},
	{http.MethodGet, "/api/v1/documents/{id}/content", ScopeRead},
	{http.MethodPost, "/api/v1/search/query", ScopeRead},
	{http.MethodGet, "/api/v1/connectors", ScopeRead},
	{http.MethodGet, "/api/v1/integrations/connections", ScopeRead},
	{http.MethodPost, "/api/v1/search/ask", ScopeAsk},
	{http.MethodGet, "/api/v1/search/ask/stream", ScopeAsk},
	{http.MethodPost, "/api/v1/knowledge/export", ScopeExport},
	{http.MethodPost, "/api/v1/knowledge/export/zip", ScopeExport},
	// The asynchronous export, for callers whose archive is too large to hold
	// a request open (the sync routes stay for small, selected-id exports).
	{http.MethodPost, "/api/v1/knowledge/exports", ScopeExport},
	{http.MethodGet, "/api/v1/knowledge/exports/{id}/download", ScopeExport},
	{http.MethodPost, "/api/v1/documents/upload", ScopeWrite},
	{http.MethodPost, "/api/v1/documents/capture", ScopeWrite},
	{http.MethodPatch, "/api/v1/documents/{id}/content", ScopeWrite},
}

// auditedScopes: token calls with these scopes are written to the audit log.
var auditedScopes = map[string]bool{ScopeWrite: true, ScopeExport: true}

var uuidSegment = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// MatchPublicRoute finds the public route for a request. Path parameters
// only match UUIDs, so static siblings ("/documents/trash", "/documents/
// clearance") never match "/documents/{id}".
func MatchPublicRoute(method, path string) (PublicRoute, bool) {
	if method == http.MethodHead {
		method = http.MethodGet
	}
	path = strings.TrimSuffix(path, "/")
	segs := strings.Split(path, "/")
	for _, rt := range PublicAPIRoutes {
		if rt.Method != method {
			continue
		}
		ps := strings.Split(rt.Pattern, "/")
		if len(ps) != len(segs) {
			continue
		}
		ok := true
		for i := range ps {
			if strings.HasPrefix(ps[i], "{") {
				if !uuidSegment.MatchString(segs[i]) {
					ok = false
					break
				}
				continue
			}
			if ps[i] != segs[i] {
				ok = false
				break
			}
		}
		if ok {
			return rt, true
		}
	}
	return PublicRoute{}, false
}

// APITokenVerifier resolves a raw token to its workspace, owner and scopes,
// failing on unknown, revoked or expired tokens and on owners who lost
// access (platform.MCPTokenService.VerifyToken).
type APITokenVerifier func(ctx context.Context, raw string) (orgID, userID uuid.UUID, scopes []string, err error)

// APITokenConfig enables personal access tokens on the public REST routes.
type APITokenConfig struct {
	Verify  APITokenVerifier
	Limiter *RateLimiter
	Audit   AuditSink
	// PerTokenLimit / PerIPLimit are requests per Window (defaults 120 / 300
	// per minute).
	PerTokenLimit int64
	PerIPLimit    int64
	Window        time.Duration
}

// SetAPITokens turns on token authentication for PublicAPIRoutes. Without
// it, tokens are refused everywhere (401) as before.
func (m *AuthMiddleware) SetAPITokens(cfg APITokenConfig) {
	if cfg.PerTokenLimit <= 0 {
		cfg.PerTokenLimit = 120
	}
	if cfg.PerIPLimit <= 0 {
		cfg.PerIPLimit = 300
	}
	if cfg.Window <= 0 {
		cfg.Window = time.Minute
	}
	m.apiTokens = &cfg
}

func hasScope(scopes []string, want string) bool {
	for _, s := range scopes {
		if strings.EqualFold(strings.TrimSpace(s), want) {
			return true
		}
	}
	return false
}

func tooMany(w http.ResponseWriter, window time.Duration, msg string) {
	w.Header().Set("Retry-After", strconv.Itoa(int(window.Seconds())))
	response.Error(w, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", msg, nil)
}

// serveAPIToken authenticates a personal access token on a public route and
// builds the same identity a session gets (membership role ids included), so
// the shared read rule applies unchanged.
func (m *AuthMiddleware) serveAPIToken(w http.ResponseWriter, r *http.Request, raw string, reqCtx *types.RequestContext, next http.Handler) {
	cfg := m.apiTokens
	ctx := r.Context()

	// Per-IP window first: this is the unauthenticated-until-verified
	// surface. Like the other pre-auth limiters it fails closed.
	if n, ok := cfg.Limiter.count(ctx, "rl:tokip:"+clientIP(r), cfg.Window); !ok {
		response.Error(w, http.StatusServiceUnavailable, "RATE_LIMITER_UNAVAILABLE", "Service temporarily unavailable", nil)
		return
	} else if n > cfg.PerIPLimit {
		tooMany(w, cfg.Window, "Too many requests from this address, slow down")
		return
	}

	route, ok := MatchPublicRoute(r.Method, r.URL.Path)
	if !ok {
		response.Error(w, http.StatusForbidden, "SESSION_REQUIRED", "this endpoint requires a signed-in session", nil)
		return
	}

	orgID, userID, scopes, err := cfg.Verify(ctx, raw)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "INVALID_TOKEN", "Invalid, expired or revoked access token", nil)
		return
	}
	if !hasScope(scopes, route.Scope) {
		response.Error(w, http.StatusForbidden, "INSUFFICIENT_SCOPE", "This token lacks the '"+route.Scope+"' scope", map[string]any{"required_scope": route.Scope})
		return
	}

	sum := sha256.Sum256([]byte(raw))
	hash := hex.EncodeToString(sum[:])
	if n, ok := cfg.Limiter.count(ctx, "rl:tok:"+hash[:32], cfg.Window); ok && n > cfg.PerTokenLimit {
		tooMany(w, cfg.Window, "Token rate limit exceeded")
		return
	}

	if m.pgClient == nil {
		response.Error(w, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "Couldn't verify the token", nil)
		return
	}
	// A suspended workspace's tokens stop working too.
	var suspended bool
	if err := m.pgClient.Pool.QueryRow(ctx, `SELECT COALESCE((SELECT suspended_at IS NOT NULL FROM organizations WHERE id = $1), FALSE)`, orgID).Scan(&suspended); err == nil && suspended {
		response.Error(w, http.StatusForbidden, "WORKSPACE_SUSPENDED", "This workspace has been suspended", nil)
		return
	}
	// Audience binding (RFC 8707): tokens minted through the OAuth flow are
	// issued for the MCP endpoint only and never work on the REST API.
	var tokenID string
	var viaOAuth bool
	if err := m.pgClient.Pool.QueryRow(ctx, `SELECT id::text, oauth_grant_id IS NOT NULL FROM mcp_access_tokens WHERE token_hash = $1`, hash).Scan(&tokenID, &viaOAuth); err != nil {
		response.Error(w, http.StatusUnauthorized, "INVALID_TOKEN", "Invalid, expired or revoked access token", nil)
		return
	}
	if viaOAuth {
		response.Error(w, http.StatusUnauthorized, "TOKEN_AUDIENCE_MISMATCH", "This token was issued to an OAuth connector for the MCP endpoint and can't be used with the REST API; create a personal access token in Settings → Connect AI", nil)
		return
	}
	// The token verifier already required an active membership; read the
	// role for the same rules a session gets.
	mb, err := m.lookupMembership(ctx, userID, orgID)
	if err != nil || mb.status != "active" || mb.role == "" {
		response.Error(w, http.StatusUnauthorized, "INVALID_TOKEN", "Invalid, expired or revoked access token", nil)
		return
	}
	if mb.role == RoleViewer && !isReadMethod(r.Method) && !viewerMayWrite(r.URL.Path) {
		response.Error(w, http.StatusForbidden, "READ_ONLY_ROLE", "Viewers can't make changes in this workspace", nil)
		return
	}

	reqCtx.Identity = &types.Identity{
		UserID:         userID,
		OrganizationID: orgID,
		Roles:          mb.identityRoles(),
		Permissions:    m.permissionsForRoles(ctx, mb.roleIDs()),
		// A token never bypasses RBAC the way a super-admin session does.
		IsSuperAdmin: false,
		APIToken:     &types.APITokenRef{ID: tokenID, Scopes: scopes, Scope: route.Scope},
	}
	r = r.WithContext(postgres.WithOrgID(types.ToContext(ctx, reqCtx), orgID))

	if cfg.Audit == nil || !auditedScopes[route.Scope] {
		next.ServeHTTP(w, r)
		return
	}
	start := time.Now()
	rw := NewResponseWriterWrapper(w)
	next.ServeHTTP(rw, r)
	outcome := "success"
	if rw.StatusCode >= 400 {
		outcome = "failure"
	}
	cfg.Audit.Log(r.Context(), "api_token "+r.Method+" "+r.URL.Path, "api_token", tokenID, nil,
		map[string]interface{}{"scope": route.Scope, "token_id": tokenID, "status": rw.StatusCode},
		outcome, int(time.Since(start).Milliseconds()), r)
}
