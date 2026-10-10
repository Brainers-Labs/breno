package integrations

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func pgPool(t *testing.T) *pgxpool.Pool {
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

// Against Postgres: an expired connection reconnected in Nango (same
// connection id) is recorded on the same `connectors` row, keeping its sync
// settings and attribution; its activity lists the row's own jobs, logs and
// health only.
func TestRepositoryReconnectKeepsRowAndActivity_PG(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	org, user := uuid.New(), uuid.New()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM connectors WHERE org_id = $1`, org)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, user)
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, org)
	})
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'M3 Org')`, org); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, email, name, status) VALUES ($1, $2, 'U', 'active')`, user, "m3-"+user.String()[:8]+"@example.com"); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool)
	n := &fakeNango{}
	svc := NewService(n, repo, nil)
	a := Actor{OrgID: org, UserID: user, Role: "owner"}

	if err := repo.Upsert(ctx, org, "slack", "slack", "Slack", "conn-1", &user); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	rows, _ := repo.List(ctx, org)
	if len(rows) != 1 {
		t.Fatalf("rows %d", len(rows))
	}
	id := rows[0].ID
	// Upsert also records the connection's webhook route, in the same
	// statement: a Nango auth webhook names only the connection, and this is
	// what maps it back to the workspace that owns it.
	var routed uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT connector_id FROM connector_webhook_routes
		WHERE provider = 'nango' AND route_key = $1`, NangoRouteKey("slack", "conn-1")).Scan(&routed); err != nil {
		t.Fatalf("webhook route not recorded: %v", err)
	}
	if routed != id {
		t.Fatalf("route points at %s, connector is %s", routed, id)
	}
	if err := repo.SetSync(ctx, org, id, "EveryDay", map[string]any{"channels": []any{"C1"}}); err != nil {
		t.Fatalf("set sync: %v", err)
	}
	if err := repo.MarkExpired(ctx, org, "slack", "conn-1"); err != nil {
		t.Fatal(err)
	}
	sess, err := svc.Reconnect(ctx, a, id)
	if err != nil || len(n.reconnects) != 1 || n.reconnects[0] != "slack/conn-1" || sess.ConnectionID != id {
		t.Fatalf("reconnect %+v %v %v", sess, err, n.reconnects)
	}
	// Reconcile after the Connect window closes: Nango still has conn-1.
	if err := repo.Upsert(ctx, org, "slack", "slack", "Slack", "conn-1", nil); err != nil {
		t.Fatalf("re-upsert: %v", err)
	}
	rows, _ = repo.List(ctx, org)
	if len(rows) != 1 || rows[0].ID != id || rows[0].State != "Connected" {
		t.Fatalf("after reconnect: %+v", rows)
	}
	if rows[0].ConnectedBy == nil || *rows[0].ConnectedBy != user {
		t.Fatalf("attribution lost: %v", rows[0].ConnectedBy)
	}
	if rows[0].Sync == nil || rows[0].Sync.Policy != "EveryDay" || !rows[0].Sync.Syncable {
		t.Fatalf("sync settings lost: %+v", rows[0].Sync)
	}

	// Activity: this row's jobs (newest first, with the error), logs, health.
	var job1, job2 uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO sync_jobs (connector_id, org_id, state, items_processed, items_failed, started_at, finished_at, created_at)
		VALUES ($1, $2, 'Completed', 12, 1, NOW() - interval '2 hours', NOW() - interval '2 hours', NOW() - interval '2 hours') RETURNING id`, id, org).Scan(&job1); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO sync_jobs (connector_id, org_id, state, error_message, started_at, finished_at)
		VALUES ($1, $2, 'Failed', 'slack: token revoked', NOW(), NOW()) RETURNING id`, id, org).Scan(&job2); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO sync_logs (job_id, connector_id, log_level, message) VALUES ($1, $2, 'error', '[messages] sync failed: token revoked')`, job2, id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO connector_health (connector_id, last_success_sync, last_failed_sync, average_duration_ms) VALUES ($1, NOW() - interval '2 hours', NOW(), 900)`, id); err != nil {
		t.Fatal(err)
	}
	act, err := svc.Activity(ctx, a, id)
	if err != nil {
		t.Fatalf("activity: %v", err)
	}
	if act.State != "Connected" || len(act.Jobs) != 2 || act.Jobs[0].ID != job2.String() || act.Jobs[0].Error != "slack: token revoked" ||
		act.Jobs[1].ItemsProcessed != 12 || act.Jobs[1].ItemsFailed != 1 {
		t.Fatalf("jobs %+v", act.Jobs)
	}
	if len(act.Logs) != 1 || act.Logs[0].Level != "error" || act.Logs[0].JobID == nil || *act.Logs[0].JobID != job2.String() {
		t.Fatalf("logs %+v", act.Logs)
	}
	if act.Health == nil || act.Health.AverageDurationMS != 900 || act.Health.LastFailedSync == nil {
		t.Fatalf("health %+v", act.Health)
	}
	// Another workspace can't read it.
	if _, err := svc.Activity(ctx, Actor{OrgID: uuid.New()}, id); err != ErrNotFound {
		t.Fatalf("cross-workspace activity err = %v", err)
	}

	// The periodic reconcile doesn't reset a failing (or healthy) connection
	// to Connected — its sync backoff keys off that state.
	if _, err := pool.Exec(ctx, `UPDATE connectors SET state = 'Error' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if err := repo.Upsert(ctx, org, "slack", "slack", "Slack", "conn-1", nil); err != nil {
		t.Fatal(err)
	}
	if rows, _ = repo.List(ctx, org); rows[0].State != "Error" {
		t.Fatalf("reconcile clobbered the sync state: %s", rows[0].State)
	}
}
