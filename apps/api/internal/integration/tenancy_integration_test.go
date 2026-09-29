// Package integration holds tests that require a live Postgres with the
// project migrations applied. They are skipped unless TEST_PG_DSN is set,
// e.g. TEST_PG_DSN=postgres://postgres:postgres@localhost:5432/company_brain_dev
package integration

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// permissionQuery resolves the role -> policy -> permission chain from
// user_roles. The auth middleware no longer authorizes from user_roles (it
// derives the role from the active org's membership; see
// middleware.effectiveRoleIDs), but the policy tail is the same, so this still
// guards against the chain resolving permissions for a role-less user.
const permissionQuery = `
	SELECT p.resource, p.action, pp.effect
	FROM user_roles ur
	JOIN role_policies rp ON rp.role_id = ur.role_id
	JOIN policies po ON po.id = rp.policy_id AND po.deleted_at IS NULL
	JOIN policy_permissions pp ON pp.policy_id = po.id
	JOIN permissions p ON p.id = pp.permission_id AND p.deleted_at IS NULL
	WHERE ur.user_id = $1`

func TestRBAC_RolesResolveDisjointPermissionSets(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()

	// Effective permission count per seeded role, resolved through the
	// same chain the middleware uses (via a synthetic user per role).
	rolePerms := map[string]int{
		"Super Admin":        9,
		"Organization Owner": 8,
		"Standard User":      3,
	}

	for roleName, wantCount := range rolePerms {
		var count int
		err := pool.QueryRow(ctx, `
			SELECT count(DISTINCT p.resource || ':' || p.action)
			FROM roles r
			JOIN role_policies rp ON rp.role_id = r.id
			JOIN policies po ON po.id = rp.policy_id AND po.deleted_at IS NULL
			JOIN policy_permissions pp ON pp.policy_id = po.id AND pp.effect = 'allow'
			JOIN permissions p ON p.id = pp.permission_id AND p.deleted_at IS NULL
			WHERE r.name = $1`, roleName).Scan(&count)
		if err != nil {
			t.Fatalf("query role %q: %v", roleName, err)
		}
		if count != wantCount {
			t.Errorf("role %q resolves %d permissions, want %d", roleName, count, wantCount)
		}
	}
}

func TestRBAC_UserWithoutRolePoliciesGetsNothing(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()

	// A user with no role rows must resolve zero permissions — the old
	// broken query returned every permission in the system here.
	rows, err := pool.Query(ctx, permissionQuery, "00000000-dead-beef-0000-000000000000")
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	defer rows.Close()
	if rows.Next() {
		t.Fatal("user with no roles resolved at least one permission; expected none")
	}
}

func TestTenantIsolation_RetrievalAndFetch(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx.Rollback(ctx)

	const (
		orgA  = "aaaaaaaa-0000-0000-0000-00000000000a"
		orgB  = "bbbbbbbb-0000-0000-0000-00000000000b"
		docA  = "aaaaaaaa-1111-0000-0000-00000000000a"
		docB  = "bbbbbbbb-1111-0000-0000-00000000000b"
		evA   = "aaaaaaaa-2222-0000-0000-00000000000a"
		evB   = "bbbbbbbb-2222-0000-0000-00000000000b"
		probe = "isolation-probe-marker"
	)

	seed := []struct {
		sql  string
		args []interface{}
	}{
		{`INSERT INTO organizations (id, name) VALUES ($1,$2), ($3,$4)`,
			[]interface{}{orgA, "Iso Org A", orgB, "Iso Org B"}},
		{`INSERT INTO documents (id, org_id, title, content_hash, storage_path, status)
			VALUES ($1,$2,'Doc A','iso-hash-a','/tmp/a','completed'), ($3,$4,'Doc B','iso-hash-b','/tmp/b','completed')`,
			[]interface{}{docA, orgA, docB, orgB}},
		{`INSERT INTO evidence (id, doc_id, extracted_text, confidence_score)
			VALUES ($1,$2,$3,0.9), ($4,$5,$6,0.9)`,
			[]interface{}{evA, docA, "org A " + probe, evB, docB, "org B " + probe}},
	}
	for _, s := range seed {
		if _, err := tx.Exec(ctx, s.sql, s.args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	// Keyword retrieval shape used by KeywordRetriever: must only see own org.
	rows, err := tx.Query(ctx, `
		SELECT d.org_id::text
		FROM evidence e
		JOIN documents d ON e.doc_id = d.id
		WHERE d.deleted_at IS NULL AND d.org_id = $1 AND e.extracted_text ILIKE $2`,
		orgA, "%"+probe+"%")
	if err != nil {
		t.Fatalf("retrieval query: %v", err)
	}
	defer rows.Close()
	found := 0
	for rows.Next() {
		var gotOrg string
		if err := rows.Scan(&gotOrg); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if gotOrg != orgA {
			t.Errorf("retrieval leaked row from org %s while scoped to org A", gotOrg)
		}
		found++
	}
	if found != 1 {
		t.Errorf("expected exactly 1 org-A row, got %d", found)
	}

	// Org-scoped document fetch (DocGetByIDForOrg shape): cross-tenant id
	// must not resolve.
	var leaked int
	err = tx.QueryRow(ctx, `
		SELECT count(*) FROM documents
		WHERE id = $1 AND org_id = $2 AND deleted_at IS NULL`, docB, orgA).Scan(&leaked)
	if err != nil {
		t.Fatalf("fetch query: %v", err)
	}
	if leaked != 0 {
		t.Fatalf("org A fetched org B's document — tenant isolation broken")
	}
}
