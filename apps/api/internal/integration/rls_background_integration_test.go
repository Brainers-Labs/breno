package integration

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"company-brain/api/internal/application/notifications"
	"company-brain/api/internal/config"
	connDomain "company-brain/api/internal/connector/domain"
	connInfra "company-brain/api/internal/connector/infrastructure"
	"company-brain/api/internal/infrastructure/database/postgres"
	memDomain "company-brain/api/internal/intelligence/memory/domain"
	memInfra "company-brain/api/internal/intelligence/memory/infrastructure"
	"github.com/google/uuid"
)

// appClient connects the way production does with DB_RLS_ENFORCE=true: as the
// non-superuser brainers_app role, with app.current_org set per connection
// from the context.
func appClient(t *testing.T) *postgres.Client {
	t.Helper()
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	// Migration 088 clears the role's published dev password, so give it a
	// test-only one for the duration of the test (as the superuser in
	// TEST_PG_DSN) and clear it again afterwards.
	const testPassword = "brainers_app_integration_test"
	admin := testPool(t)
	if _, err := admin.Exec(context.Background(), `ALTER ROLE brainers_app PASSWORD '`+testPassword+`'`); err != nil {
		t.Skipf("brainers_app unavailable: %v", err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), `ALTER ROLE brainers_app PASSWORD NULL`) })
	cfg := &config.Config{}
	cfg.DB = dbConfigFromDSN(t, dsn)
	cfg.DB.User, cfg.DB.Password = "brainers_app", testPassword
	cfg.DB.RLSEnforce = true
	c, err := postgres.NewClient(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Skipf("brainers_app unavailable: %v", err)
	}
	t.Cleanup(c.Close)
	return c
}

// Under enforced RLS, work that runs off the request path must still reach
// its own org's rows, and a request scoped to one org must never see
// another's — even when a repository is asked for them by id.
func TestRLS_BackgroundWorkIsScopedPerOrg(t *testing.T) {
	admin := testPool(t)
	app := appClient(t)
	a, b := newTeam(t, admin), newTeam(t, admin)
	ctx := context.Background()

	repo := memInfra.NewPostgresMemoryRepository(app.Pool)

	// Background write (no request context) lands in its own org.
	due := time.Now().Add(30 * time.Minute).UTC().Format(time.RFC3339)
	val, _ := json.Marshal(map[string]string{"id": "c1", "text": "send the proposal", "due": due, "status": "pending"})
	promise := memRecord(a.org, &a.member, memDomain.ScopePrivate, "commitment:c1")
	promise.Value = val
	promise.Category = memDomain.CategoryWhatIPromised
	if err := repo.SaveRecord(ctx, promise); err != nil {
		t.Fatalf("background save under RLS: %v", err)
	}

	// Maintenance enumerates orgs and sees each org's rows.
	orgs, err := repo.ListOrgIDs(ctx)
	if err != nil || len(orgs) == 0 {
		t.Fatalf("ListOrgIDs under RLS: %v (%d orgs)", err, len(orgs))
	}
	recs, err := repo.ListRecords(memDomain.AsSystem(ctx), a.org, memDomain.LayerLongTerm)
	if err != nil || len(recs) != 1 {
		t.Fatalf("system list of org A under RLS: %d records, err %v", len(recs), err)
	}

	// A request scoped to org B cannot read org A's memory, even by id.
	asB := memDomain.WithViewer(postgres.WithOrgID(ctx, b.org), b.owner)
	if _, err := repo.GetRecordByID(asB, a.org, promise.ID); err == nil {
		t.Error("a request in org B read org A's memory")
	}

	// The obligation daemon alerts the promise's owner — and only them.
	n, err := notifications.NewObligationDaemon(app, slog.New(slog.NewTextHandler(io.Discard, nil))).CheckAndAlert(ctx)
	if err != nil {
		t.Fatalf("obligation daemon under RLS: %v", err)
	}
	if n < 1 {
		t.Fatal("obligation daemon found no due commitment under RLS")
	}
	var toOwner, toOthers int
	_ = admin.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE user_id = $1`, a.member).Scan(&toOwner)
	_ = admin.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE user_id = ANY($1)`,
		[]uuid.UUID{a.owner, a.viewer, b.owner, b.member, b.viewer}).Scan(&toOthers)
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM notifications WHERE user_id = ANY($1)`,
			[]uuid.UUID{a.owner, a.member, a.viewer, b.owner, b.member, b.viewer})
	})
	if toOwner != 1 || toOthers != 0 {
		t.Errorf("obligation alerts: %d to the promise's owner (want 1), %d to others (want 0)", toOwner, toOthers)
	}

	// Connector credentials: a background sync reaches its own org's secret;
	// a request in another org cannot read it by connector id.
	connID := uuid.New()
	if _, err := admin.Exec(ctx, `INSERT INTO connectors (id, org_id, name, provider_name) VALUES ($1, $2, 'slack', 'slack')`, connID, a.org); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), `DELETE FROM connectors WHERE id = $1`, connID) })
	conns := connInfra.NewPostgresConnectorRepository(app.Pool)
	cred := &connDomain.ConnectorCredential{ConnectorID: connID.String(), OrgID: a.org.String(), AuthType: "oauth2", EncryptedPayload: []byte(`{"access_token":"x"}`), CreatedAt: time.Now()}
	if err := conns.SaveCredential(ctx, cred); err != nil {
		t.Fatalf("background credential save under RLS: %v", err)
	}
	if _, err := conns.GetCredential(ctx, connID.String()); err != nil {
		t.Errorf("background credential read under RLS: %v", err)
	}
	if _, err := conns.GetCredential(postgres.WithOrgID(ctx, b.org), connID.String()); err == nil {
		t.Error("a request in org B read org A's connector credential")
	}
}
