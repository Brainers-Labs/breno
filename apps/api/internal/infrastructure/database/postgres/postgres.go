package postgres

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"company-brain/api/internal/config"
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
