package postgres

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"company-brain/api/internal/config"
	"github.com/jackc/pgx/v5"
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

	// Row-Level Security engagement (H1.1). When enabled, every connection
	// handed out of the pool has app.current_org set from the request/worker
	// context just before use, and reset when returned — so the RLS policies
	// in migration 023 actually filter by tenant instead of sitting inert.
	// Gated by config so it can be rolled out with the brainers_app role
	// without changing dev behavior.
	if cfg.DB.RLSEnforce {
		poolConfig.BeforeAcquire = func(ctx context.Context, conn *pgx.Conn) bool {
			org := orgIDFromContext(ctx)
			// set_config(..., false) = session scope; applied before the
			// caller sees the connection, so no cross-tenant leak window.
			if _, err := conn.Exec(ctx, "SELECT set_config('app.current_org', $1, false)", org); err != nil {
				return false // drop a connection we couldn't scope
			}
			return true
		}
		poolConfig.AfterRelease = func(conn *pgx.Conn) bool {
			// Clear the tenant before the connection returns to the pool so a
			// later acquire without an org context cannot inherit it.
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if _, err := conn.Exec(ctx, "SELECT set_config('app.current_org', '', false)"); err != nil {
				return false
			}
			return true
		}
	}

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

func (c *Client) Ping(ctx context.Context) error {
	if c.Pool == nil {
		return fmt.Errorf("postgres pool not initialized")
	}
	return c.Pool.Ping(ctx)
}
