package integration

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// TestRLS_IsolatesTenantsWithoutAppFilter is the H1.1 acceptance test: with
// the application-layer WHERE clause deliberately omitted, Row-Level Security
// alone must confine each tenant to its own rows, and an unset tenant must
// see nothing (fail closed). Runs as the non-superuser brainers_app role via
// SET ROLE so the policies actually engage (superusers bypass RLS).
func TestRLS_IsolatesTenantsWithoutAppFilter(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()

	const (
		orgA = "a0000000-0000-0000-0000-0000000000aa"
		orgB = "b0000000-0000-0000-0000-0000000000bb"
		docA = "a1111111-0000-0000-0000-0000000000aa"
		docB = "b1111111-0000-0000-0000-0000000000bb"
	)

	// Seed. organizations is the tenant root and carries no policy, so it is
	// written under a bare context; the documents are tenant-scoped, so each is
	// written under the org that owns it (a single statement cannot satisfy
	// WITH CHECK for two tenants under a forced-RLS role).
	mustExec(t, context.Background(), pool,
		`INSERT INTO organizations (id,name) VALUES ($1,'RLS A'),($2,'RLS B') ON CONFLICT DO NOTHING`, orgA, orgB)
	mustExec(t, orgScope(uuid.MustParse(orgA)), pool,
		`INSERT INTO documents (id,org_id,title,content_hash,storage_path,status)
			VALUES ($1,$2,'A','rls-ha','/a','completed') ON CONFLICT DO NOTHING`, docA, orgA)
	mustExec(t, orgScope(uuid.MustParse(orgB)), pool,
		`INSERT INTO documents (id,org_id,title,content_hash,storage_path,status)
			VALUES ($1,$2,'B','rls-hb','/b','completed') ON CONFLICT DO NOTHING`, docB, orgB)
	t.Cleanup(func() {
		_, _ = pool.Exec(orgScope(uuid.MustParse(orgA)), `DELETE FROM documents WHERE id = ANY($1)`, []string{docA})
		_, _ = pool.Exec(orgScope(uuid.MustParse(orgB)), `DELETE FROM documents WHERE id = ANY($1)`, []string{docB})
		_, _ = pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = ANY($1)`, []string{orgA, orgB})
	})

	// Acquire one connection so SET ROLE / SET app.current_org persist across
	// the queries under test.
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "SET ROLE brainers_app"); err != nil {
		t.Skipf("brainers_app role unavailable (migration 023 not applied?): %v", err)
	}
	defer conn.Exec(ctx, "RESET ROLE")

	countDocs := func() int {
		// NOTE: no WHERE org_id clause — isolation is RLS's job here.
		var n int
		if err := conn.QueryRow(ctx, "SELECT count(*) FROM documents").Scan(&n); err != nil {
			t.Fatalf("count: %v", err)
		}
		return n
	}

	// Unset tenant → fail closed.
	if _, err := conn.Exec(ctx, "RESET app.current_org"); err != nil {
		t.Fatalf("reset var: %v", err)
	}
	if n := countDocs(); n != 0 {
		t.Errorf("with no tenant set, expected 0 visible docs, got %d", n)
	}

	// Org A → only A's row (the seed inserts exactly one doc per org, but
	// other tests may leave rows; assert A is visible and B is not).
	if _, err := conn.Exec(ctx, "SET app.current_org = '"+orgA+"'"); err != nil {
		t.Fatalf("set orgA: %v", err)
	}
	var visibleB int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM documents WHERE id = $1", docB).Scan(&visibleB); err != nil {
		t.Fatalf("query: %v", err)
	}
	if visibleB != 0 {
		t.Errorf("org A can see org B's document through RLS (leak)")
	}
	var visibleA int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM documents WHERE id = $1", docA).Scan(&visibleA); err != nil {
		t.Fatalf("query: %v", err)
	}
	if visibleA != 1 {
		t.Errorf("org A cannot see its own document under RLS")
	}
}
