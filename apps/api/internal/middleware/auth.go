package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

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
}

func NewAuthMiddleware(jwtProvider *security.JWTProvider, pgClient *postgres.Client, redisClient *redis.Client) *AuthMiddleware {
	return &AuthMiddleware{
		jwtProvider: jwtProvider,
		pgClient:    pgClient,
		redisClient: redisClient,
	}
}

// loadPermissions resolves the effective permission set for a user through the
// full RBAC chain: user_roles -> role_policies -> policies -> policy_permissions
// -> permissions. A 'deny' effect on any policy wins over 'allow'.
func (m *AuthMiddleware) loadPermissions(ctx context.Context, userID uuid.UUID) map[string]struct{} {
	cacheKey := "perm:user:" + userID.String()
	if m.redisClient != nil && m.redisClient.Client != nil {
		if cached, err := m.redisClient.Client.Get(ctx, cacheKey).Result(); err == nil {
			var keys []string
			if json.Unmarshal([]byte(cached), &keys) == nil {
				permissions := make(map[string]struct{}, len(keys))
				for _, k := range keys {
					permissions[k] = struct{}{}
				}
				return permissions
			}
		}
	}

	permissions := make(map[string]struct{})
	rows, err := m.pgClient.Pool.Query(ctx, `
		SELECT p.resource, p.action, pp.effect
		FROM user_roles ur
		JOIN role_policies rp ON rp.role_id = ur.role_id
		JOIN policies po ON po.id = rp.policy_id AND po.deleted_at IS NULL
		JOIN policy_permissions pp ON pp.policy_id = po.id
		JOIN permissions p ON p.id = pp.permission_id AND p.deleted_at IS NULL
		WHERE ur.user_id = $1`, userID)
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
			claims, err := m.jwtProvider.VerifyToken(token)
			if err == nil {
				var status string
				err = m.pgClient.Pool.QueryRow(r.Context(), "SELECT status FROM users WHERE id = $1 AND deleted_at IS NULL", claims.UserID).Scan(&status)
				if err == nil && status == "active" {
					permissions := m.loadPermissions(r.Context(), claims.UserID)

					reqCtx.Identity = &types.Identity{
						UserID:           claims.UserID,
						OrganizationID:   claims.OrganizationID,
						Roles:            []types.Role{{Name: claims.Role}},
						Permissions:      permissions,
						SessionID:        claims.SessionID,
						IsSuperAdmin:     claims.IsSuperAdmin,
						IsServiceAccount: claims.IsServiceAccount,
					}
					ctx := postgres.WithOrgID(types.ToContext(r.Context(), reqCtx), claims.OrganizationID)
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
			}
		}

		// 2. Try API Key validation (Service Accounts)
		apiKey := r.Header.Get("X-API-Key")
		if apiKey != "" {
			hashBytes := sha256.Sum256([]byte(apiKey))
			hashedKey := hex.EncodeToString(hashBytes[:])

			var saID, orgID uuid.UUID
			var saName string
			var enabled bool
			err := m.pgClient.Pool.QueryRow(r.Context(), `
				SELECT sa.id, sa.org_id, sa.name, sa.enabled 
				FROM service_accounts sa
				JOIN service_account_keys sak ON sak.service_account_id = sa.id
				WHERE sak.key_hash = $1 AND sak.deleted_at IS NULL AND (sak.expires_at IS NULL OR sak.expires_at > NOW())`,
				hashedKey).Scan(&saID, &orgID, &saName, &enabled)

			if err == nil && enabled {
				permissions := make(map[string]struct{})
				rows, err := m.pgClient.Pool.Query(r.Context(), `
					SELECT p.resource, p.action 
					FROM permissions p
					JOIN service_account_permissions sap ON sap.permission_id = p.id
					WHERE sap.service_account_id = $1 AND p.deleted_at IS NULL`, saID)
				if err == nil {
					defer rows.Close()
					for rows.Next() {
						var res, act string
						if err := rows.Scan(&res, &act); err == nil {
							permissions[res+":"+act] = struct{}{}
						}
					}
				}

				reqCtx.Identity = &types.Identity{
					UserID:           saID,
					OrganizationID:   orgID,
					Roles:            []types.Role{{Name: "Service Account"}},
					Permissions:      permissions,
					IsSuperAdmin:     false,
					IsServiceAccount: true,
				}

				_, _ = m.pgClient.Pool.Exec(r.Context(), "UPDATE service_account_keys SET last_used = NOW() WHERE key_hash = $1", hashedKey)

				ctx := postgres.WithOrgID(types.ToContext(r.Context(), reqCtx), orgID)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
		}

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
