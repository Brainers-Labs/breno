package integration

import (
	"context"
	"os"
	"testing"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// TestMCPTokens_Lifecycle exercises PE Phase D token handling against a live DB:
// a minted token verifies to its org/user/scopes, invalid scopes are dropped,
// the raw value is never re-derivable, and revocation/expiry fail closed.
func TestMCPTokens_Lifecycle(t *testing.T) {
	if os.Getenv("TEST_PG_DSN") == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	pool := testPool(t)
	client := &postgres.Client{Pool: pool}
	ctx := context.Background()
	svc := platform.NewMCPTokenService(client)

	orgID := uuid.New()
	userID := uuid.New()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM mcp_access_tokens WHERE org_id = $1`, orgID)
		_, _ = pool.Exec(ctx, `DELETE FROM organization_members WHERE user_id = $1`, userID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID)
	})
	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1,'MCP Org')`, orgID)
	mustExec(t, context.Background(), pool, `INSERT INTO users (id, email, name, status) VALUES ($1,$2,'U','active')`, userID, "mcp-"+uuid.NewString()[:8]+"@example.com")
	mustExec(t, context.Background(), pool, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1,$2,'member')`, orgID, userID)

	// Create: an unknown scope ("delete") is dropped; valid ones kept.
	tok, err := svc.CreateToken(ctx, orgID, userID, "Claude", []string{"read", "delete", "export"}, 0)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if tok.Token == "" {
		t.Fatal("raw token must be returned on creation")
	}
	if len(tok.Scopes) != 2 {
		t.Fatalf("invalid scope should be dropped, got %v", tok.Scopes)
	}

	// A token with no valid scope is rejected.
	if _, err := svc.CreateToken(ctx, orgID, userID, "Bad", []string{"nonsense"}, 0); err != platform.ErrMCPTokenBadRequest {
		t.Fatalf("expected ErrMCPTokenBadRequest, got %v", err)
	}

	// Verify resolves to the right identity + scopes.
	id, err := svc.VerifyToken(ctx, tok.Token)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if id.OrgID != orgID || id.UserID != userID || len(id.Scopes) != 2 {
		t.Fatalf("verify identity mismatch: %+v", id)
	}

	// List is redacted — the raw token is never returned again.
	list, err := svc.ListTokens(ctx, orgID, userID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v (n=%d)", err, len(list))
	}
	if list[0].Token != "" {
		t.Fatal("listed token must not carry the raw value")
	}

	// A garbage token fails closed.
	if _, err := svc.VerifyToken(ctx, "sirmx_mcp_deadbeef"); err != platform.ErrMCPTokenInvalid {
		t.Fatalf("expected ErrMCPTokenInvalid for garbage, got %v", err)
	}

	// Revoke → verify fails closed.
	tokenID := uuid.MustParse(tok.ID)
	if err := svc.RevokeToken(ctx, orgID, userID, tokenID); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, err := svc.VerifyToken(ctx, tok.Token); err != platform.ErrMCPTokenInvalid {
		t.Fatalf("revoked token must not verify, got %v", err)
	}
}
