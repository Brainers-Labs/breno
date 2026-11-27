package platform

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// mcpTokenPrefix makes a leaked token recognizable in logs/secret scanners.
const mcpTokenPrefix = "sirmx_mcp_" // #nosec G101 -- token marker prefix, not a credential

// ValidMCPScopes are the capabilities an external AI client can be granted.
// read = search/fetch/list documents and sources, ask = grounded Q&A,
// export = knowledge bundles, write = capture notes and links (owned by the
// token's user).
var ValidMCPScopes = []string{"read", "ask", "export", "write"}

var (
	// ErrMCPTokenInvalid covers unknown, revoked, and expired tokens alike, so
	// the endpoint doesn't reveal which of the three a guessed token was.
	ErrMCPTokenInvalid = errors.New("invalid or revoked MCP token")
	// ErrMCPTokenBadRequest: malformed create input.
	ErrMCPTokenBadRequest = errors.New("a token name and at least one valid scope are required")
)

// MCPTokenService owns the lifecycle of external MCP access tokens.
type MCPTokenService struct {
	pg *postgres.Client
}

func NewMCPTokenService(pg *postgres.Client) *MCPTokenService {
	return &MCPTokenService{pg: pg}
}

// MCPToken is the owner-facing view. Token is populated exactly once — on
// creation — and never again (only the hash is stored).
type MCPToken struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Scopes     []string   `json:"scopes"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	Token      string     `json:"token,omitempty"`
}

// MCPTokenIdentity is what a verified bearer token resolves to.
type MCPTokenIdentity struct {
	OrgID  uuid.UUID
	UserID uuid.UUID
	Scopes []string
}

func hashMCPToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// CreateToken mints a token scoped to the caller's CURRENT org. ttlDays <= 0
// means no expiry. The raw token is returned once and never stored.
func (s *MCPTokenService) CreateToken(ctx context.Context, orgID, userID uuid.UUID, name string, scopes []string, ttlDays int) (*MCPToken, error) {
	name = strings.TrimSpace(name)
	cleaned := make([]string, 0, len(scopes))
	for _, sc := range scopes {
		sc = strings.ToLower(strings.TrimSpace(sc))
		for _, valid := range ValidMCPScopes {
			if sc == valid {
				cleaned = append(cleaned, sc)
				break
			}
		}
	}
	if name == "" || len(cleaned) == 0 {
		return nil, ErrMCPTokenBadRequest
	}

	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	raw := mcpTokenPrefix + hex.EncodeToString(buf)

	var expiresAt *time.Time
	if ttlDays > 0 {
		t := time.Now().Add(time.Duration(ttlDays) * 24 * time.Hour)
		expiresAt = &t
	}

	var tok MCPToken
	err := s.pg.Pool.QueryRow(ctx, `
		INSERT INTO mcp_access_tokens (org_id, user_id, name, token_hash, scopes, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, name, scopes, created_at, expires_at`,
		orgID, userID, name, hashMCPToken(raw), cleaned, expiresAt,
	).Scan(&tok.ID, &tok.Name, &tok.Scopes, &tok.CreatedAt, &tok.ExpiresAt)
	if err != nil {
		return nil, err
	}
	tok.Token = raw
	return &tok, nil
}

// ListTokens returns the caller's tokens for their current org, redacted.
func (s *MCPTokenService) ListTokens(ctx context.Context, orgID, userID uuid.UUID) ([]MCPToken, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT id, name, scopes, created_at, expires_at, last_used_at
		FROM mcp_access_tokens
		WHERE org_id = $1 AND user_id = $2 AND revoked_at IS NULL AND oauth_grant_id IS NULL
		ORDER BY created_at DESC`, orgID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MCPToken, 0)
	for rows.Next() {
		var t MCPToken
		if err := rows.Scan(&t.ID, &t.Name, &t.Scopes, &t.CreatedAt, &t.ExpiresAt, &t.LastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// RevokeToken kills a token. Owner-scoped: a user can only revoke their own.
func (s *MCPTokenService) RevokeToken(ctx context.Context, orgID, userID, id uuid.UUID) error {
	ct, err := s.pg.Pool.Exec(ctx, `
		UPDATE mcp_access_tokens SET revoked_at = NOW()
		WHERE id = $1 AND org_id = $2 AND user_id = $3 AND revoked_at IS NULL AND oauth_grant_id IS NULL`, id, orgID, userID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrMCPTokenInvalid
	}
	return nil
}

// AdminListTokens returns ALL active tokens for the org (across all users).
func (s *MCPTokenService) AdminListTokens(ctx context.Context, orgID uuid.UUID) ([]MCPToken, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT t.id, t.name, t.scopes, t.created_at, t.expires_at, t.last_used_at,
		       COALESCE(u.email, t.user_id::text) AS user_email
		FROM mcp_access_tokens t
		LEFT JOIN users u ON u.id = t.user_id
		WHERE t.org_id = $1 AND t.revoked_at IS NULL AND t.oauth_grant_id IS NULL
		ORDER BY t.created_at DESC`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MCPToken, 0)
	for rows.Next() {
		var t MCPToken
		var userLabel string
		if err := rows.Scan(&t.ID, &t.Name, &t.Scopes, &t.CreatedAt, &t.ExpiresAt, &t.LastUsedAt, &userLabel); err != nil {
			return nil, err
		}
		// Store the user email in Token field as a transport hack — not exposed
		// to the client; the handler strips it before responding.
		t.Token = userLabel
		out = append(out, t)
	}
	return out, rows.Err()
}

// AdminRevokeToken revokes any token in the org (admin override).
func (s *MCPTokenService) AdminRevokeToken(ctx context.Context, orgID, id uuid.UUID) error {
	ct, err := s.pg.Pool.Exec(ctx, `
		UPDATE mcp_access_tokens SET revoked_at = NOW()
		WHERE id = $1 AND org_id = $2 AND revoked_at IS NULL`, id, orgID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrMCPTokenInvalid
	}
	return nil
}

// AdminTokenWithUser is the admin-facing token view that includes owner info.
type AdminTokenWithUser struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Scopes     []string   `json:"scopes"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	OwnerEmail string     `json:"owner_email"`
}

// AdminListTokensWithOwner is like AdminListTokens but returns a cleaner struct.
func (s *MCPTokenService) AdminListTokensWithOwner(ctx context.Context, orgID uuid.UUID) ([]AdminTokenWithUser, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT t.id, t.name, t.scopes, t.created_at, t.expires_at, t.last_used_at,
		       COALESCE(u.email, t.user_id::text) AS user_email
		FROM mcp_access_tokens t
		LEFT JOIN users u ON u.id = t.user_id
		WHERE t.org_id = $1 AND t.revoked_at IS NULL AND t.oauth_grant_id IS NULL
		ORDER BY t.created_at DESC`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AdminTokenWithUser, 0)
	for rows.Next() {
		var t AdminTokenWithUser
		if err := rows.Scan(&t.ID, &t.Name, &t.Scopes, &t.CreatedAt, &t.ExpiresAt, &t.LastUsedAt, &t.OwnerEmail); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// VerifyToken resolves a raw bearer token to its identity, failing closed on
// unknown, revoked, or expired tokens — and on tokens whose owner is no longer
// an active member of the token's workspace, whose account is not active
// (disabled, erased, soft-deleted), or whose workspace is deleted or scheduled
// for deletion. All of it is one indexed lookup (token_hash is unique) joined
// to the owner, membership and workspace rows, so revoking access anywhere in
// the product takes effect on the token's next call. last_used_at is updated
// best-effort.
func (s *MCPTokenService) VerifyToken(ctx context.Context, raw string) (*MCPTokenIdentity, error) {
	if !strings.HasPrefix(raw, mcpTokenPrefix) {
		return nil, ErrMCPTokenInvalid
	}
	var id MCPTokenIdentity
	var tokenID uuid.UUID
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT t.id, t.org_id, t.user_id, t.scopes
		FROM mcp_access_tokens t
		JOIN users u ON u.id = t.user_id
		JOIN organization_members om ON om.org_id = t.org_id AND om.user_id = t.user_id
		JOIN organizations o ON o.id = t.org_id
		WHERE t.token_hash = $1
		  AND t.revoked_at IS NULL
		  AND (t.expires_at IS NULL OR t.expires_at > NOW())
		  AND u.deleted_at IS NULL AND u.status = 'active'
		  AND om.deleted_at IS NULL
		  AND o.deleted_at IS NULL AND o.deletion_scheduled_for IS NULL`,
		hashMCPToken(raw)).Scan(&tokenID, &id.OrgID, &id.UserID, &id.Scopes)
	if err != nil {
		return nil, ErrMCPTokenInvalid
	}
	_, _ = s.pg.Pool.Exec(ctx, `UPDATE mcp_access_tokens SET last_used_at = NOW() WHERE id = $1`, tokenID)
	return &id, nil
}

// RevokeMemberTokensSQL / RevokeUserTokensSQL / RevokeOrgTokensSQL revoke
// tokens when access ends (member removal, account erasure, workspace
// deletion). They are exported as SQL so callers can run them inside the same
// transaction as the change that ends access. VerifyToken would already
// reject these tokens; revoking makes it permanent and visible in the token
// lists, so restoring a membership or workspace never silently revives them.
//
// Each also revokes the matching OAuth grants (oauth_server.go), so a
// connected app's refresh token dies with the access it was minted under.
// The grant update runs as a data-modifying CTE: one statement, same args.
// #nosec G101 -- SQL statements, not credentials
const (
	RevokeMemberTokensSQL = `WITH g AS (UPDATE oauth_grants SET revoked_at = NOW(), revoke_reason = 'membership ended' WHERE org_id = $1 AND user_id = $2 AND revoked_at IS NULL)
		UPDATE mcp_access_tokens SET revoked_at = NOW() WHERE org_id = $1 AND user_id = $2 AND revoked_at IS NULL`
	RevokeUserTokensSQL = `WITH g AS (UPDATE oauth_grants SET revoked_at = NOW(), revoke_reason = 'account closed' WHERE user_id = $1 AND revoked_at IS NULL)
		UPDATE mcp_access_tokens SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`
	RevokeOrgTokensSQL = `WITH g AS (UPDATE oauth_grants SET revoked_at = NOW(), revoke_reason = 'workspace deleted' WHERE org_id = $1 AND revoked_at IS NULL)
		UPDATE mcp_access_tokens SET revoked_at = NOW() WHERE org_id = $1 AND revoked_at IS NULL`
)
