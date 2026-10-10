package integration

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/compliance"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/security"
	"company-brain/api/internal/shared/httpx"
	"company-brain/api/internal/workspacesecurity"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// mcpLifecycleFixture is one workspace with an owner and a member, each
// holding a live MCP token for it.
type mcpLifecycleFixture struct {
	pool                    *pgxpool.Pool
	svc                     *platform.MCPTokenService
	orgID, ownerID, userID  uuid.UUID
	ownerToken, memberToken string
}

func newMCPLifecycleFixture(t *testing.T) *mcpLifecycleFixture {
	t.Helper()
	pool := testPool(t)
	ctx := context.Background()
	f := &mcpLifecycleFixture{
		pool:    pool,
		svc:     platform.NewMCPTokenService(&postgres.Client{Pool: pool}),
		orgID:   uuid.New(),
		ownerID: uuid.New(),
		userID:  uuid.New(),
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM mcp_access_tokens WHERE org_id = $1`, f.orgID)
		_, _ = pool.Exec(orgScope(f.orgID), `DELETE FROM audit_logs WHERE org_id = $1`, f.orgID)
		_, _ = pool.Exec(ctx, `DELETE FROM organization_members WHERE org_id = $1`, f.orgID)
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, f.orgID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []uuid.UUID{f.ownerID, f.userID})
	})
	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1, 'Token Lifecycle Org')`, f.orgID)
	for _, u := range []uuid.UUID{f.ownerID, f.userID} {
		mustExec(t, context.Background(), pool, `INSERT INTO users (id, email, name, status) VALUES ($1, $2, 'U', 'active')`, u, "tok-"+u.String()[:8]+"@example.com")
	}
	mustExec(t, context.Background(), pool, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, 'owner')`, f.orgID, f.ownerID)
	mustExec(t, context.Background(), pool, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, 'member')`, f.orgID, f.userID)

	f.ownerToken = f.mint(t, f.ownerID)
	f.memberToken = f.mint(t, f.userID)
	return f
}

func (f *mcpLifecycleFixture) mint(t *testing.T, userID uuid.UUID) string {
	t.Helper()
	tok, err := f.svc.CreateToken(context.Background(), f.orgID, userID, "Claude", []string{"read"}, 0)
	if err != nil {
		t.Fatalf("mint token: %v", err)
	}
	return tok.Token
}

func (f *mcpLifecycleFixture) mustVerify(t *testing.T, raw string, userID uuid.UUID) {
	t.Helper()
	id, err := f.svc.VerifyToken(context.Background(), raw)
	if err != nil {
		t.Fatalf("expected token to verify, got %v", err)
	}
	if id.OrgID != f.orgID || id.UserID != userID {
		t.Fatalf("identity mismatch: %+v", id)
	}
}

func (f *mcpLifecycleFixture) mustReject(t *testing.T, raw, why string) {
	t.Helper()
	if _, err := f.svc.VerifyToken(context.Background(), raw); err != platform.ErrMCPTokenInvalid {
		t.Fatalf("%s: expected ErrMCPTokenInvalid, got %v", why, err)
	}
}

// liveTokens counts the not-revoked tokens matching a filter in this org.
func (f *mcpLifecycleFixture) liveTokens(t *testing.T, userID *uuid.UUID) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), `
		SELECT COUNT(*) FROM mcp_access_tokens
		WHERE org_id = $1 AND revoked_at IS NULL AND ($2::uuid IS NULL OR user_id = $2)`,
		f.orgID, userID).Scan(&n); err != nil {
		t.Fatalf("count tokens: %v", err)
	}
	return n
}

func TestMCPToken_ActiveMemberAccepted(t *testing.T) {
	f := newMCPLifecycleFixture(t)
	f.mustVerify(t, f.memberToken, f.userID)
	f.mustVerify(t, f.ownerToken, f.ownerID)
}

func TestMCPToken_RejectedAfterRevoke(t *testing.T) {
	f := newMCPLifecycleFixture(t)
	ctx := context.Background()
	list, err := f.svc.ListTokens(ctx, f.orgID, f.userID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v (n=%d)", err, len(list))
	}
	if err := f.svc.RevokeToken(ctx, f.orgID, f.userID, uuid.MustParse(list[0].ID)); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	f.mustReject(t, f.memberToken, "revoked token")
	f.mustVerify(t, f.ownerToken, f.ownerID)
}

func TestMCPToken_RejectedAfterMemberRemoval(t *testing.T) {
	f := newMCPLifecycleFixture(t)
	users := platform.NewUserService(&postgres.Client{Pool: f.pool}, security.NewPasswordHasher())
	if err := users.DeleteUser(context.Background(), f.userID, f.orgID, f.ownerID); err != nil {
		t.Fatalf("remove member: %v", err)
	}
	f.mustReject(t, f.memberToken, "removed member")
	if n := f.liveTokens(t, &f.userID); n != 0 {
		t.Fatalf("removed member's tokens must be revoked, %d live", n)
	}
	f.mustVerify(t, f.ownerToken, f.ownerID) // other members unaffected
}

func TestMCPToken_RejectedWithoutMembershipEvenIfNotRevoked(t *testing.T) {
	// A membership ended by any path (not only DeleteUser) must stop the token.
	f := newMCPLifecycleFixture(t)
	mustExec(t, context.Background(), f.pool, `UPDATE organization_members SET deleted_at = NOW() WHERE org_id = $1 AND user_id = $2`, f.orgID, f.userID)
	f.mustReject(t, f.memberToken, "soft-deleted membership")
	mustExec(t, context.Background(), f.pool, `UPDATE organization_members SET deleted_at = NULL WHERE org_id = $1 AND user_id = $2`, f.orgID, f.userID)
	mustExec(t, context.Background(), f.pool, `UPDATE users SET status = 'disabled' WHERE id = $1`, f.userID)
	f.mustReject(t, f.memberToken, "disabled account")
}

func TestMCPToken_RejectedAfterEraseUser(t *testing.T) {
	f := newMCPLifecycleFixture(t)
	if err := compliance.NewService(f.pool).EraseUser(context.Background(), f.orgID, f.userID); err != nil {
		t.Fatalf("erase: %v", err)
	}
	f.mustReject(t, f.memberToken, "erased user")
	if n := f.liveTokens(t, &f.userID); n != 0 {
		t.Fatalf("erased user's tokens must be revoked, %d live", n)
	}
	f.mustVerify(t, f.ownerToken, f.ownerID)
}

func TestMCPToken_RejectedAfterWorkspaceDeletionScheduled(t *testing.T) {
	f := newMCPLifecycleFixture(t)
	svc := workspacesecurity.NewService(f.pool, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	owner := httpx.Actor{OrgID: f.orgID, UserID: f.ownerID, Role: "owner"}
	if _, err := svc.ScheduleDeletion(context.Background(), owner, "Token Lifecycle Org"); err != nil {
		t.Fatalf("schedule deletion: %v", err)
	}
	f.mustReject(t, f.memberToken, "workspace scheduled for deletion (member)")
	f.mustReject(t, f.ownerToken, "workspace scheduled for deletion (owner)")
	if n := f.liveTokens(t, nil); n != 0 {
		t.Fatalf("all workspace tokens must be revoked, %d live", n)
	}

	// Restoring the workspace does not revive the revoked tokens; a fresh
	// token works again.
	if _, err := svc.RestoreWorkspace(context.Background(), owner); err != nil {
		t.Fatalf("restore: %v", err)
	}
	f.mustReject(t, f.ownerToken, "revoked token after restore")
	f.mustVerify(t, f.mint(t, f.ownerID), f.ownerID)
}

func TestMCPToken_RejectedForDeletedWorkspace(t *testing.T) {
	f := newMCPLifecycleFixture(t)
	mustExec(t, context.Background(), f.pool, `UPDATE organizations SET deleted_at = NOW() WHERE id = $1`, f.orgID)
	f.mustReject(t, f.memberToken, "soft-deleted workspace")
}
