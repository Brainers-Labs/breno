package middleware

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"company-brain/api/internal/security"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"company-brain/api/internal/infrastructure/database/postgres"
)

type AuthMiddleware struct {
	jwtProvider *security.JWTProvider
	pgClient    *postgres.Client
}

func NewAuthMiddleware(jwtProvider *security.JWTProvider, pgClient *postgres.Client) *AuthMiddleware {
	return &AuthMiddleware{
		jwtProvider: jwtProvider,
		pgClient:    pgClient,
	}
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
					permissions := make(map[string]struct{})
					rows, err := m.pgClient.Pool.Query(r.Context(), `
						SELECT p.resource, p.action 
						FROM permissions p
						JOIN policy_permissions pp ON pp.permission_id = p.id
						JOIN user_roles ur ON ur.user_id = $1
						JOIN roles r ON r.id = ur.role_id
						JOIN policies po ON po.id = pp.policy_id
						WHERE p.deleted_at IS NULL`, claims.UserID)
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
						UserID:           claims.UserID,
						OrganizationID:   claims.OrganizationID,
						Roles:            []types.Role{{Name: claims.Role}},
						Permissions:      permissions,
						SessionID:        claims.SessionID,
						IsSuperAdmin:     claims.IsSuperAdmin,
						IsServiceAccount: claims.IsServiceAccount,
					}
					next.ServeHTTP(w, r.WithContext(types.ToContext(r.Context(), reqCtx)))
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

				next.ServeHTTP(w, r.WithContext(types.ToContext(r.Context(), reqCtx)))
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
