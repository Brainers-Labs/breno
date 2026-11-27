// Package postgrestest opens database pools for tests that need to behave the
// way the API behaves: tenant-scoped, under row-level security.
//
// It exists because the two halves of that sentence pull in opposite
// directions. A test that opens a bare pgxpool runs as whoever TEST_PG_DSN
// names — the superuser in CI — and a superuser is exempt from the policies,
// so every table looks wide open whether or not it has a policy. Run the same
// test as a non-superuser and it fails on the tables that are covered, not on
// the ones that are not: the difference the suite needs to see is the one the
// hook in postgres.ScopeEveryConnection makes.
package postgrestest

import (
	"context"
	"os"
	"testing"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool returns a pool against TEST_PG_DSN with the API's tenant-scoping hook
// installed, skipping the test when there is no DSN. Queries are scoped to
// whatever org the context carries (postgres.WithOrgID); a context with no org
// sees no tenant rows at all — which is the point, and is how a test proves an
// unscoped read is empty rather than merely filtered in Go.
func Pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		if os.Getenv("CI") == "true" {
			t.Fatal("TEST_PG_DSN is required in CI; the integration tests must not skip silently")
		}
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse TEST_PG_DSN: %v", err)
	}
	postgres.ScopeEveryConnection(cfg)

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}
