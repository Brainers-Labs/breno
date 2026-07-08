package integration

import (
	"context"
	"io"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"testing"

	"company-brain/api/internal/config"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// TestRLS_PoolSetsOrgFromContext proves the runtime wiring the first audit
// found missing: with DB.RLSEnforce on, a connection taken from the pool has
// app.current_org set from the request/worker context (via postgres.WithOrgID),
// and cleared when no org is present. This is what makes the migration-023
// policies actually engage in production instead of sitting inert.
func TestRLS_PoolSetsOrgFromContext(t *testing.T) {
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}

	cfg := &config.Config{}
	cfg.DB = dbConfigFromDSN(t, dsn)
	cfg.DB.RLSEnforce = true

	client, err := postgres.NewClient(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	defer client.Close()

	org := uuid.New()

	// With an org in context, the GUC must reflect it.
	var got string
	ctx := postgres.WithOrgID(context.Background(), org)
	if err := client.Pool.QueryRow(ctx, "SELECT current_setting('app.current_org', true)").Scan(&got); err != nil {
		t.Fatalf("query with org: %v", err)
	}
	if got != org.String() {
		t.Fatalf("expected app.current_org=%s, got %q", org, got)
	}

	// Without an org in context, the GUC must be empty (RLS fails closed).
	var empty string
	if err := client.Pool.QueryRow(context.Background(), "SELECT current_setting('app.current_org', true)").Scan(&empty); err != nil {
		t.Fatalf("query without org: %v", err)
	}
	if empty != "" {
		t.Fatalf("expected empty app.current_org without context org, got %q", empty)
	}
}

func dbConfigFromDSN(t *testing.T, dsn string) config.DBConfig {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	pw, _ := u.User.Password()
	ssl := u.Query().Get("sslmode")
	if ssl == "" {
		ssl = "disable"
	}
	return config.DBConfig{
		Host:     u.Hostname(),
		Port:     u.Port(),
		User:     u.User.Username(),
		Password: pw,
		Name:     strings.TrimPrefix(u.Path, "/"),
		SSLMode:  ssl,
	}
}
