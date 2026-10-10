package postgres

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"company-brain/api/internal/config"
	"company-brain/api/internal/observability/dbtrace"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Client struct {
	Pool *pgxpool.Pool
	log  *slog.Logger
}

func NewClient(cfg *config.Config, log *slog.Logger) (*Client, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	portVal, err := strconv.Atoi(cfg.DB.Port)
	if err != nil {
		portVal = 5432
	}

	sslMode := cfg.DB.SSLMode
	if sslMode == "" {
		sslMode = "disable"
	}
	dsn := fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=%s",
		cfg.DB.User,
		cfg.DB.Password,
		cfg.DB.Host,
		portVal,
		cfg.DB.Name,
		sslMode,
	)

	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to parse postgres dsn config: %w", err)
	}

	// Configure connection pooling variables
	poolConfig.MaxConns = 25
	poolConfig.MinConns = 5
	poolConfig.MaxConnIdleTime = 15 * time.Minute
	poolConfig.MaxConnLifetime = 1 * time.Hour

	// Row-Level Security engagement (H1.1). Gated by config so it can be
	// rolled out with the brainers_app role without changing dev behavior.
	if cfg.DB.RLSEnforce {
		ScopeEveryConnection(poolConfig)
	}

	// OpenTelemetry tracing of every statement (10E). The tracer is inert
	// without a configured exporter, so it composes with the RLS hook above
	// without changing its behavior: BeforeAcquire still sets app.current_org
	// on the connection, and only the spans change when a collector is set.
	poolConfig.ConnConfig.Tracer = dbtrace.NewTracer()

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create postgres connection pool: %w", err)
	}

	// Verify connectivity
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("failed to ping postgres server: %w", err)
	}

	log.Info("Successfully established PostgreSQL connection pool",
		slog.String("host", cfg.DB.Host),
		slog.Int("port", portVal),
		slog.String("db", cfg.DB.Name),
	)

	return &Client{
		Pool: pool,
		log:  log,
	}, nil
}

func (c *Client) Close() {
	if c.Pool != nil {
		c.log.Info("Shutting down PostgreSQL connection pool gracefully")
		c.Pool.Close()
	}
}

// NewClientWithDSN connects to an explicit DSN with a small pool.
//
// It exists for the commands that are not the API — the migrator runs before
// the API exists, as a role the API must not use, and has no business
// building a full config (which refuses to load without an AI credential and
// a dozen other settings that have nothing to do with schema changes).
func NewClientWithDSN(ctx context.Context, dsn string, log *slog.Logger) (*Client, error) {
	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to parse postgres dsn: %w", err)
	}
	// A migrator is a short-lived single-threaded process: a large pool would
	// hold connections it never uses, against a database that is possibly
	// still starting.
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

func (c *Client) Ping(ctx context.Context) error {
	if c.Pool == nil {
		return fmt.Errorf("postgres pool not initialized")
	}
	return c.Pool.Ping(ctx)
}
