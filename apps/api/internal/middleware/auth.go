package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"

	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/governance/actionpolicy"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/infrastructure/database/redis"
	"company-brain/api/internal/security"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

// permissionCacheTTL bounds how long a revoked role keeps working; keep it short.
const permissionCacheTTL = 60 * time.Second

type AuthMiddleware struct {
	jwtProvider *security.JWTProvider
	pgClient    *postgres.Client
	redisClient *redis.Client
	// apiTokens enables personal access tokens on PublicAPIRoutes (nil: off).
	apiTokens *APITokenConfig
}

func NewAuthMiddleware(jwtProvider *security.JWTProvider, pgClient *postgres.Client, redisClient *redis.Client) *AuthMiddleware {
	return &AuthMiddleware{
		jwtProvider: jwtProvider,
		pgClient:    pgClient,
		redisClient: redisClient,
	}
}

// Seeded RBAC roles (migrations 009/017).
var (
	superAdminRoleID   = access.SuperAdminRoleID
	orgOwnerRoleID     = access.OrgOwnerRoleID
	standardUserRoleID = access.StandardUserRoleID
)

// Workspace membership roles (migration 075).
const (
	RoleOwner  = "owner"
	RoleAdmin  = "admin"
	RoleMember = "member"
	RoleViewer = "viewer"
)

// roleIDForMembership maps a workspace membership role to the RBAC role whose
// policies apply inside that workspace. Owners and admins manage the
// workspace; members and viewers get the standard policy (viewers are further
// limited to reads by the Authenticate middleware). Unknown values — including
// pre-075 spellings that slipped through — never escalate.
func roleIDForMembership(role string) uuid.UUID {
	return access.RoleIDForMembership(role)
}

// membership is who the caller is inside the active workspace.
type membership struct {
	status             string
	role               string // "" when not a member
	platformSuperAdmin bool
	// sessionRevoked: the session behind the token was revoked (signed out
	// from Settings → Security); takes effect on the next request.
	sessionRevoked bool
	// requireMFA: the workspace requires two-factor sign-in; userMFA: the
	// caller has it set up.
	requireMFA, userMFA bool
	// deletionScheduled: the workspace is scheduled for deletion — access
	// stops right away except for the owner restoring it.
	deletionScheduled bool
	// suspended: the platform team has suspended this workspace (abuse,
	// non-payment, a security hold). Access stops right away, except for what
	// lets someone sign out or switch to another workspace.
	suspended bool
}

// lookupSessionState adds session, MFA and deletion state for the request's
// token. Kept separate from lookupMembership so permission resolution keeps
// its single cheap query.
func (m *AuthMiddleware) lookupSessionState(ctx context.Context, mb *membership, userID, orgID, sessionID uuid.UUID) error {
	return m.pgClient.Pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM sessions WHERE id = $3 AND revoked_at IS NOT NULL),
		       COALESCE((SELECT require_mfa FROM organizations WHERE id = $2), FALSE),
		       COALESCE((SELECT mfa_enabled_at IS NOT NULL FROM users WHERE id = $1), FALSE),
		       COALESCE((SELECT deletion_scheduled_for IS NOT NULL FROM organizations WHERE id = $2), FALSE),
		       COALESCE((SELECT suspended_at IS NOT NULL FROM organizations WHERE id = $2), FALSE)`,
		userID, orgID, sessionID).Scan(&mb.sessionRevoked, &mb.requireMFA, &mb.userMFA, &mb.deletionScheduled, &mb.suspended)
}

// mfaSetupAllowlist is what a member of an MFA-required workspace may still
// call before enrolling: their session, profile and the enrollment itself.
var mfaSetupAllowlist = []string{
	"/api/v1/auth/",
	"/api/v1/me",
	"/api/v1/security/mfa",
	"/api/v1/organizations",
	"/api/v1/workspaces",
}

// deletionAllowlist is what still works in a workspace scheduled for
// deletion: signing out, switching away, and (for the owner) restoring it.
var suspendedAllowlist = []string{
	"/api/v1/auth/",
	"/api/v1/me",
	"/api/v1/organizations",
	"/api/v1/workspaces",
}

var deletionAllowlist = []string{
	"/api/v1/auth/",
	"/api/v1/me",
	"/api/v1/organizations",
	"/api/v1/workspaces",
	"/api/v1/security/workspace",
}

// uploadTokenMayCall is the whole list of calls an upload token can make.
func uploadTokenMayCall(method, path string) bool {
	if method != http.MethodPost {
		return false
	}
	return path == "/api/v1/documents/upload" || path == "/api/v1/documents/upload/bulk"
}

func pathAllowed(path string, list []string) bool {
	for _, p := range list {
		base := strings.TrimSuffix(p, "/")
		if path == base || strings.HasPrefix(path, base+"/") {
			return true
		}
	}
	return false
}

// lookupMembership reads the caller's account status, their role in orgID and
// whether they hold the platform Super Admin role, in one round trip. It is
// deliberately not cached: removing a member or changing their role must take
// effect on their next request. user_roles is not workspace-scoped (it once
// held Organization Owner for everyone), so it only ever contributes the
// platform Super Admin role.
func (m *AuthMiddleware) lookupMembership(ctx context.Context, userID, orgID uuid.UUID) (membership, error) {
	var mb membership
	var role *string
	err := m.pgClient.Pool.QueryRow(ctx, `
		SELECT u.status,
		       (SELECT role FROM organization_members
		         WHERE org_id = $2 AND user_id = $1 AND deleted_at IS NULL),
		       EXISTS (SELECT 1 FROM user_roles WHERE user_id = $1 AND role_id = $3)
		FROM users u
		WHERE u.id = $1 AND u.deleted_at IS NULL`,
		userID, orgID, superAdminRoleID).Scan(&mb.status, &role, &mb.platformSuperAdmin)
	if err != nil {
		return mb, err
	}
	if role != nil {
		mb.role = strings.ToLower(*role)
	}
	return mb, nil
}

// roleIDs returns the RBAC roles that apply for this membership.
func (mb membership) roleIDs() []uuid.UUID {
	return access.MembershipRoleIDs(mb.role, mb.platformSuperAdmin)
}

// identityRoles keeps the membership role name first (callers read
// Roles[0].Name) and carries the RBAC role ids so role-based label grants
// apply on every read path.
func (mb membership) identityRoles() []types.Role {
	roles := []types.Role{{Name: mb.role}}
	if mb.role != "" {
		roles[0].ID = roleIDForMembership(mb.role)
	}
	if mb.platformSuperAdmin {
		roles = append(roles, types.Role{ID: superAdminRoleID, Name: "super_admin"})
	}
	return roles
}

// effectiveRoleIDs returns the RBAC roles that apply to userID inside orgID.
// A user with no active membership in orgID gets no roles.
func (m *AuthMiddleware) effectiveRoleIDs(ctx context.Context, userID, orgID uuid.UUID) []uuid.UUID {
	mb, err := m.lookupMembership(ctx, userID, orgID)
	if err != nil {
		return nil
	}
	return mb.roleIDs()
}

// loadPermissions resolves the effective permission set for a user inside the
// active workspace.
func (m *AuthMiddleware) loadPermissions(ctx context.Context, userID, orgID uuid.UUID) map[string]struct{} {
	return m.permissionsForRoles(ctx, m.effectiveRoleIDs(ctx, userID, orgID))
}

// permissionsForRoles resolves role -> role_policies -> policies ->
// policy_permissions -> permissions. A 'deny' effect on any policy wins over
// 'allow'. The result depends only on the role set, so it is cached per set.
func (m *AuthMiddleware) permissionsForRoles(ctx context.Context, roleIDs []uuid.UUID) map[string]struct{} {
	permissions := make(map[string]struct{})
	if len(roleIDs) == 0 {
		return permissions
	}
	ids := make([]string, len(roleIDs))
	for i, id := range roleIDs {
		ids[i] = id.String()
	}
	sort.Strings(ids)
	cacheKey := "perm:roles:" + strings.Join(ids, ",")
	if m.redisClient != nil && m.redisClient.Client != nil {
		if cached, err := m.redisClient.Client.Get(ctx, cacheKey).Result(); err == nil {
			var keys []string
			if json.Unmarshal([]byte(cached), &keys) == nil {
				for _, k := range keys {
					permissions[k] = struct{}{}
				}
				return permissions
			}
		}
	}

	rows, err := m.pgClient.Pool.Query(ctx, `
		SELECT p.resource, p.action, pp.effect
		FROM role_policies rp
		JOIN policies po ON po.id = rp.policy_id AND po.deleted_at IS NULL
		JOIN policy_permissions pp ON pp.policy_id = po.id
		JOIN permissions p ON p.id = pp.permission_id AND p.deleted_at IS NULL
		WHERE rp.role_id = ANY($1)`, roleIDs)
	if err != nil {
		return permissions
	}
	defer rows.Close()

	denied := make(map[string]struct{})
	for rows.Next() {
		var res, act, effect string
		if err := rows.Scan(&res, &act, &effect); err != nil {
			continue
		}
		key := res + ":" + act
		if effect == "deny" {
			denied[key] = struct{}{}
		} else {
			permissions[key] = struct{}{}
		}
	}
	for key := range denied {
		delete(permissions, key)
	}

	if m.redisClient != nil && m.redisClient.Client != nil {
		keys := make([]string, 0, len(permissions))
		for k := range permissions {
			keys = append(keys, k)
		}
		if payload, err := json.Marshal(keys); err == nil {
			m.redisClient.Client.Set(ctx, cacheKey, payload, permissionCacheTTL)
		}
	}
	return permissions
}

// viewerMayWrite lists the non-GET endpoints a viewer may still call: reads
// that take a request body (asking, memory recall, graph search/query), their
// own session and profile, and their own notifications. Everything else that mutates is
// refused for viewers.
var viewerWriteAllowlist = []string{
	"/api/v1/auth/",
	"/api/v1/me",
	"/api/v1/search/ask",
	"/api/v1/search/query",
	"/api/v1/search/feedback",
	"/api/v1/intelligence/memory/recall",
	"/api/v1/graph/search",
	"/api/v1/graph/query",
	"/api/v1/notifications/",
	"/api/v1/invitations/",
	"/api/v1/context-bridge/detect",
}

func viewerMayWrite(path string) bool {
	// Match whole path segments only: "/api/v1/me" must not admit
	// "/api/v1/meetings".
	for _, p := range viewerWriteAllowlist {
		base := strings.TrimSuffix(p, "/")
		if path == base || strings.HasPrefix(path, base+"/") {
			return true
		}
	}
	return false
}

func isReadMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

func (m *AuthMiddleware) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqCtx := types.FromContext(r.Context())
		if reqCtx == nil {
			reqCtx = &types.RequestContext{}
		}

		// 1. Try Bearer JWT validation (Human user)
		authHeader := r.Header.Get("Authorization")
		if strings.HasPrefix(authHeader, "Bearer ") {
			token := strings.TrimPrefix(authHeader, "Bearer ")
			// Personal access tokens: only on the public REST subset.
			if strings.HasPrefix(token, APITokenPrefix) {
				if m.apiTokens == nil {
					response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request credentials", nil)
					return
				}
				m.serveAPIToken(w, r, token, reqCtx, next)
				return
			}
			claims, err := m.jwtProvider.VerifyToken(token)
			if err != nil {
				// An upload token: valid only for sending a file, nothing else.
				if sc, serr := m.jwtProvider.VerifyScopedToken(token, security.ScopeUpload); serr == nil {
					if !uploadTokenMayCall(r.Method, r.URL.Path) {
						response.Error(w, http.StatusForbidden, "TOKEN_SCOPE", "This token can only upload files", nil)
						return
					}
					claims, err = sc, nil
				}
			}
			if err == nil {
				mb, err := m.lookupMembership(r.Context(), claims.UserID, claims.OrganizationID)
				if err == nil && mb.status == "active" {
					superAdmin := claims.IsSuperAdmin || mb.platformSuperAdmin
					// A token is only good for a workspace the user still
					// belongs to: removal takes effect on the next request.
					if mb.role == "" && !superAdmin {
						response.Error(w, http.StatusUnauthorized, "NOT_A_MEMBER", "You are no longer a member of this workspace", nil)
						return
					}
					if claims.SessionID != uuid.Nil {
						if err := m.lookupSessionState(r.Context(), &mb, claims.UserID, claims.OrganizationID, claims.SessionID); err != nil {
							response.Error(w, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "Couldn't verify your session", nil)
							return
						}
					}
					if mb.sessionRevoked {
						response.Error(w, http.StatusUnauthorized, "SESSION_REVOKED", "This session was signed out", nil)
						return
					}
					if mb.suspended && !pathAllowed(r.URL.Path, suspendedAllowlist) {
						response.Error(w, http.StatusForbidden, "WORKSPACE_SUSPENDED", "This workspace has been suspended. Contact support to restore it.", nil)
						return
					}
					if mb.deletionScheduled && !pathAllowed(r.URL.Path, deletionAllowlist) {
						response.Error(w, http.StatusForbidden, "WORKSPACE_DELETION_SCHEDULED", "This workspace is scheduled for deletion", nil)
						return
					}
					if mb.requireMFA && !mb.userMFA && !superAdmin && !pathAllowed(r.URL.Path, mfaSetupAllowlist) {
						response.Error(w, http.StatusForbidden, "MFA_REQUIRED", "This workspace requires two-factor authentication — set it up to continue", nil)
						return
					}
					if mb.role == RoleViewer && !isReadMethod(r.Method) && !viewerMayWrite(r.URL.Path) {
						response.Error(w, http.StatusForbidden, "READ_ONLY_ROLE", "Viewers can't make changes in this workspace", nil)
						return
					}
					permissions := m.permissionsForRoles(r.Context(), mb.roleIDs())

					reqCtx.Identity = &types.Identity{
						UserID:         claims.UserID,
						OrganizationID: claims.OrganizationID,
						Roles:          mb.identityRoles(),
						Permissions:    permissions,
						SessionID:      claims.SessionID,
						IsSuperAdmin:   claims.IsSuperAdmin,
					}
					ctx := postgres.WithOrgID(types.ToContext(r.Context(), reqCtx), claims.OrganizationID)
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
			}
		}

		// Workspace-level X-API-Key service accounts were removed: every
		// programmatic caller uses a personal access token bound to a member
		// (see APITokenPrefix), so access ends with their membership.
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request credentials", nil)
	})
}

func (m *AuthMiddleware) RequirePermission(resource, action string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reqCtx := types.FromContext(r.Context())
			if reqCtx == nil || reqCtx.Identity == nil {
				response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "User identity unauthenticated", nil)
				return
			}

			if reqCtx.Identity.IsSuperAdmin {
				next.ServeHTTP(w, r)
				return
			}

			key := resource + ":" + action
			wildcard := resource + ":*"
			if _, ok := reqCtx.Identity.Permissions[key]; ok {
				next.ServeHTTP(w, r)
				return
			}
			if _, ok := reqCtx.Identity.Permissions[wildcard]; ok {
				next.ServeHTTP(w, r)
				return
			}

			response.Error(w, http.StatusForbidden, "FORBIDDEN", "Unauthorized resource request policy limit", nil)
		})
	}
}

// RequireManager admits workspace managers only — owner, super admin or admin
// (actionpolicy.IsManager on the live membership role) — and platform super
// admins. It gates actions with workspace-wide effects: connecting sources,
// hygiene runs, graph merges and discovery. Members and viewers get 403.
func RequireManager(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqCtx := types.FromContext(r.Context())
		if reqCtx == nil || reqCtx.Identity == nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "User identity unauthenticated", nil)
			return
		}
		if reqCtx.Identity.IsSuperAdmin {
			next.ServeHTTP(w, r)
			return
		}
		for _, role := range reqCtx.Identity.Roles {
			if actionpolicy.IsManager(strings.ToLower(strings.TrimSpace(role.Name))) {
				next.ServeHTTP(w, r)
				return
			}
		}
		response.Error(w, http.StatusForbidden, "FORBIDDEN", "Only workspace owners and admins can do this", nil)
	})
}
