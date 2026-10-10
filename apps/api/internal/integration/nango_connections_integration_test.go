package integration

import (
	"context"
	"testing"

	"github.com/google/uuid"

	connInfra "company-brain/api/internal/connector/infrastructure"
	"company-brain/api/internal/integrations"
)

// TestNangoConnections_RepositoryAgainstPostgres checks migration 080 and the
// integrations repository: upserts are idempotent per workspace, a
// disconnected connection is never used for actions, and one workspace's
// connection is invisible to another.
func TestNangoConnections_RepositoryAgainstPostgres(t *testing.T) {
	pool := outboxTestPool(t)
	ctx := context.Background()
	orgA, orgB, user := uuid.New(), uuid.New(), uuid.New()
	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id,name) VALUES ($1,'Nango A'),($2,'Nango B')`, orgA, orgB)
	mustExec(t, context.Background(), pool, `INSERT INTO users (id,email,name,password_hash,status) VALUES ($1,$2,'Nango User','hash','active')`, user, user.String()+"@example.com")

	repo := integrations.NewRepository(pool)
	for i := 0; i < 2; i++ { // second pass must update, not duplicate
		if err := repo.Upsert(ctx, orgA, "github-pat", "github-pat", "GitHub", "conn-1", &user); err != nil {
			t.Fatalf("upsert: %v", err)
		}
	}
	list, err := repo.List(ctx, orgA)
	if err != nil || len(list) != 1 || list[0].ConnectedBy == nil || *list[0].ConnectedBy != user || list[0].State != "Connected" {
		t.Fatalf("list %+v %v", list, err)
	}

	conn, integ, prov, ok, err := repo.FindUsable(ctx, orgA, []string{"github", "github-pat"})
	if err != nil || !ok || conn != "conn-1" || integ != "github-pat" || prov != "github-pat" {
		t.Fatalf("find usable: %q %q %q %v %v", conn, integ, prov, ok, err)
	}
	if _, _, _, ok, _ := repo.FindUsable(ctx, orgB, []string{"github-pat"}); ok {
		t.Fatal("another workspace must not see this connection")
	}
	if _, err := repo.Get(ctx, orgB, list[0].ID); err != integrations.ErrNotFound {
		t.Fatalf("cross-workspace get: %v", err)
	}

	// Native connector management and sync never see Nango-backed rows.
	native := connInfra.NewPostgresConnectorRepository(pool)
	if nl, err := native.ListConnectors(ctx, orgA.String()); err != nil || len(nl) != 0 {
		t.Fatalf("native list must exclude Nango rows: %d %v", len(nl), err)
	}
	if _, err := native.GetConnector(ctx, orgA.String(), list[0].ID.String()); err == nil {
		t.Fatal("native get must not return a Nango row")
	}

	if err := repo.MarkDisconnected(ctx, orgA, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, _, _, ok, _ := repo.FindUsable(ctx, orgA, []string{"github-pat"}); ok {
		t.Fatal("a disconnected connection must not be used")
	}
	// Reconnecting the same Nango connection revives the row.
	if err := repo.Upsert(ctx, orgA, "github-pat", "github-pat", "GitHub", "conn-1", &user); err != nil {
		t.Fatal(err)
	}
	if _, _, _, ok, _ := repo.FindUsable(ctx, orgA, []string{"github-pat"}); !ok {
		t.Fatal("reconnected connection should be usable")
	}

	// The CHECK constraint keeps native and Nango rows well-formed.
	if _, err := pool.Exec(ctx, `INSERT INTO connectors (org_id,name,provider_name,auth_backend,nango_integration) VALUES ($1,'x','x','nango','x')`, orgA); err == nil {
		t.Fatal("a Nango row without a connection id must be rejected")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO connectors (org_id,name,provider_name,nango_connection_id) VALUES ($1,'x','x','c')`, orgA); err == nil {
		t.Fatal("a native row must not carry a Nango connection id")
	}
}
