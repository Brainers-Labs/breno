package postgres

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NewScopedClientWithDSN connects to an explicit DSN with the tenant-scoping
// hook installed, so every connection carries the org in the context
// (WithOrgID) into `app.current_org`.
//
// NewClientWithDSN deliberately does not install the hook: the migrator runs
// before the schema it would set the variable for, as a role that owns the
// tables. This one is for the maintenance commands that *do* read tenant rows —
// cmd/reseal walks every workspace's encrypted credentials, and under FORCE
// row-level security a read with nothing in app.current_org returns no rows at
// all. Without the hook the job would report "nothing to do" on a database
// full of work, which is the worst possible failure for a rotation: it looks
// exactly like success.
func NewScopedClientWithDSN(ctx context.Context, dsn string, log *slog.Logger) (*Client, error) {
	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to parse postgres dsn: %w", err)
	}
	ScopeEveryConnection(poolConfig)
	// These commands are single-threaded and short-lived, like the migrator.
	poolConfig.MaxConns = 4
	poolConfig.MinConns = 1

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create postgres connection pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("failed to ping postgres server: %w", err)
	}
	return &Client{Pool: pool, log: log}, nil
}
