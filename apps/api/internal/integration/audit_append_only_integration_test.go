package integration

import (
	"context"
	"errors"
	"testing"

	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// TestAuditLogsAreAppendOnly pins migration 101: the audit trail can be
// written but never rewritten or trimmed — by the application's role, and by a
// superuser too (the trigger fires for everyone) — while deleting a whole
// workspace still takes its trail with it, because that is how the complete
// purge works.
func TestAuditLogsAreAppendOnly(t *testing.T) {
	admin := testPool(t)
	app := appClient(t)

	org, other := uuid.New(), uuid.New()
	t.Cleanup(func() {
		// Deleting the organizations removes their audit rows by cascade.
		_, _ = admin.Exec(context.Background(), `DELETE FROM organizations WHERE id = ANY($1)`, []uuid.UUID{org, other})
	})
	mustExec(t, context.Background(), admin, `INSERT INTO organizations (id, name) VALUES ($1, 'Audit Org'), ($2, 'Other Audit Org')`, org, other)

	write := func(o uuid.UUID, action string) uuid.UUID {
		t.Helper()
		id := uuid.New()
		mustExec(t, orgScope(o), admin, `INSERT INTO audit_logs (id, org_id, action, resource_type, outcome) VALUES ($1, $2, $3, 'test', 'success')`, id, o, action)
		return id
	}
	count := func(o uuid.UUID) (n int) {
		t.Helper()
		if err := admin.QueryRow(orgScope(o), `SELECT COUNT(*) FROM audit_logs WHERE org_id = $1`, o).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	denied := func(t *testing.T, what string, err error) {
		t.Helper()
		var pg *pgconn.PgError
		if err == nil {
			t.Errorf("%s: succeeded, want it refused", what)
			return
		}
		if !errors.As(err, &pg) || pg.Code != "42501" {
			t.Errorf("%s: error = %v, want SQLSTATE 42501", what, err)
		}
	}

	first := write(org, "first")
	write(org, "second")
	write(other, "other")

	t.Run("writing still works, for the app role too", func(t *testing.T) {
		ctx := postgres.ScopeToOrg(context.Background(), org)
		if _, err := app.Pool.Exec(ctx, `INSERT INTO audit_logs (org_id, action, resource_type, outcome) VALUES ($1, 'by app', 'test', 'success')`, org); err != nil {
			t.Fatalf("the app role must still be able to append: %v", err)
		}
		if n := count(org); n != 3 {
			t.Errorf("rows = %d, want 3", n)
		}
	})

	t.Run("no role can update a row", func(t *testing.T) {
		_, err := admin.Exec(orgScope(org), `UPDATE audit_logs SET action = 'rewritten', outcome = 'failure' WHERE id = $1`, first)
		denied(t, "superuser UPDATE", err)
		_, err = app.Pool.Exec(postgres.ScopeToOrg(context.Background(), org), `UPDATE audit_logs SET actor_name = 'someone else' WHERE id = $1`, first)
		denied(t, "app-role UPDATE", err)
		var action string
		if err := admin.QueryRow(orgScope(org), `SELECT action FROM audit_logs WHERE id = $1`, first).Scan(&action); err != nil || action != "first" {
			t.Errorf("row changed: action = %q, err = %v", action, err)
		}
	})

	t.Run("no role can delete a row, with or without a filter", func(t *testing.T) {
		_, err := admin.Exec(orgScope(org), `DELETE FROM audit_logs WHERE id = $1`, first)
		denied(t, "superuser DELETE by id", err)
		_, err = admin.Exec(orgScope(org), `DELETE FROM audit_logs WHERE org_id = $1`, org)
		denied(t, "superuser DELETE by workspace", err)
		_, err = app.Pool.Exec(postgres.ScopeToOrg(context.Background(), org), `DELETE FROM audit_logs WHERE org_id = $1`, org)
		denied(t, "app-role DELETE", err)
		if n := count(org); n != 3 {
			t.Errorf("rows = %d after refused deletes, want 3", n)
		}
	})

	t.Run("truncate is refused", func(t *testing.T) {
		_, err := admin.Exec(context.Background(), `TRUNCATE audit_logs`)
		denied(t, "TRUNCATE", err)
		if n := count(other); n != 1 {
			t.Errorf("another workspace's trail changed: rows = %d, want 1", n)
		}
	})

	t.Run("deleting a workspace takes its own trail and only its own", func(t *testing.T) {
		if _, err := admin.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, org); err != nil {
			t.Fatalf("workspace deletion must still work: %v", err)
		}
		if n := count(org); n != 0 {
			t.Errorf("deleted workspace left %d audit rows behind", n)
		}
		if n := count(other); n != 1 {
			t.Errorf("another workspace lost its trail: rows = %d, want 1", n)
		}
	})
}
