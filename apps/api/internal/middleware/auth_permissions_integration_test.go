package middleware

import (
	"context"
	"os"
	"testing"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Every self-serve signup holds the global Organization Owner role in
// user_roles for their own workspace. That must not carry into an org they
// were invited to as a Standard User: permissions come from the membership
// row of the active org only.
func TestLoadPermissions_ScopedToActiveOrgMembership(t *testing.T) {
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)

	alice, own, joined, stranger := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	mustExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	mustExec(`INSERT INTO users (id, email) VALUES ($1, $2)`, alice, alice.String()+"@example.test")
	for _, org := range []uuid.UUID{own, joined, stranger} {
		mustExec(`INSERT INTO organizations (id, name) VALUES ($1, $2)`, org, "org-"+org.String())
	}
	mustExec(`INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, 'owner')`, own, alice)
	mustExec(`INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, 'member')`, joined, alice)
	mustExec(`INSERT INTO user_roles (user_id, role_id) VALUES ($1, $2)`, alice, orgOwnerRoleID)
	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `DELETE FROM user_roles WHERE user_id = $1`, alice)
		_, _ = pool.Exec(c, `DELETE FROM organization_members WHERE user_id = $1`, alice)
		_, _ = pool.Exec(c, `DELETE FROM organizations WHERE id = ANY($1)`, []uuid.UUID{own, joined, stranger})
		_, _ = pool.Exec(c, `DELETE FROM users WHERE id = $1`, alice)
	})

	m := NewAuthMiddleware(nil, &postgres.Client{Pool: pool}, nil)
	adminPerms := []string{"users:write", "governance:manage", "settings:write", "audit:read"}

	inOwn := m.loadPermissions(ctx, alice, own)
	for _, p := range adminPerms {
		if _, ok := inOwn[p]; !ok {
			t.Errorf("own workspace: missing %s (have %v)", p, inOwn)
		}
	}

	inJoined := m.loadPermissions(ctx, alice, joined)
	if len(inJoined) == 0 {
		t.Error("joined org as member: expected the Standard User permission set, got none")
	}
	for _, p := range adminPerms {
		if _, ok := inJoined[p]; ok {
			t.Errorf("joined org as member: must not hold %s", p)
		}
	}

	if got := m.loadPermissions(ctx, alice, stranger); len(got) != 0 {
		t.Errorf("org with no membership: expected no permissions, got %v", got)
	}
}
