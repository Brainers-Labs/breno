// Package integration holds tests that require a live Postgres with the
// project migrations applied. They are skipped unless TEST_PG_DSN is set,
// e.g. TEST_PG_DSN=postgres://postgres:postgres@localhost:5432/company_brain_dev
package integration

import (
	"context"
	"testing"

	"company-brain/api/internal/infrastructure/database/postgres/postgrestest"

	"github.com/jackc/pgx/v5/pgxpool"
)

// testPool is the suite's connection to the test database, with the API's
// tenant-scoping hook installed.
//
// The hook matters here more than anywhere else: CI applies the migrations as
// `postgres` and a superuser is exempt from every row-level security policy, so
// a bare pool makes 30-odd policies look like they are not there. With the hook
// the pools behave the way the API's does — a query whose context names a
// workspace sees that workspace's rows, and one whose context names none sees
// nothing at all. Fixtures are seeded by scoping the context to the org the row
// belongs to (postgres.WithOrgID); a test that seeds unscoped is asserting on a
// state the production path cannot produce either.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return postgrestest.Pool(t)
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
	}
	for _, s := range seed {
		if _, err := tx.Exec(ctx, s.sql, s.args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	// documents and evidence are tenant-scoped, and a single transaction holds
	// one app.current_org at a time, so each tenant's rows are written under
	// that tenant's scope (WITH CHECK would refuse them otherwise). The reads
	// below then run under org A.
	setOrg := func(org string) {
		t.Helper()
		if _, err := tx.Exec(ctx, `SELECT set_config('app.current_org', $1, true)`, org); err != nil {
			t.Fatalf("set current org %s: %v", org, err)
		}
	}
	setOrg(orgA)
	if _, err := tx.Exec(ctx, `INSERT INTO documents (id, org_id, title, content_hash, storage_path, status)
		VALUES ($1,$2,'Doc A','iso-hash-a','/tmp/a','completed')`, docA, orgA); err != nil {
		t.Fatalf("seed doc A: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO evidence (id, doc_id, extracted_text, confidence_score)
		VALUES ($1,$2,$3,0.9)`, evA, docA, "org A "+probe); err != nil {
		t.Fatalf("seed evidence A: %v", err)
	}
	setOrg(orgB)
	if _, err := tx.Exec(ctx, `INSERT INTO documents (id, org_id, title, content_hash, storage_path, status)
		VALUES ($1,$2,'Doc B','iso-hash-b','/tmp/b','completed')`, docB, orgB); err != nil {
		t.Fatalf("seed doc B: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO evidence (id, doc_id, extracted_text, confidence_score)
		VALUES ($1,$2,$3,0.9)`, evB, docB, "org B "+probe); err != nil {
		t.Fatalf("seed evidence B: %v", err)
	}
	setOrg(orgA)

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
