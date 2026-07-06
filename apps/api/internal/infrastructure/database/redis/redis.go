package redis

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"company-brain/api/internal/config"
	"github.com/redis/go-redis/v9"
)

type Client struct {
	Client *redis.Client
	log    *slog.Logger
}

func NewClient(cfg *config.Config, log *slog.Logger) (*Client, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	rdb := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%s", cfg.Redis.Host, cfg.Redis.Port),
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})

	// Verify connectivity
	if err := rdb.Ping(ctx).Err(); err != nil {
		rdb.Close()
		return nil, fmt.Errorf("failed to ping redis server: %w", err)
	}

	log.Info("Successfully established Redis client connection",
		slog.String("host", cfg.Redis.Host),
		slog.String("port", cfg.Redis.Port),
		slog.Int("db", cfg.Redis.DB),
	)

	return &Client{
		Client: rdb,
		log:    log,
	}, nil
}

func (c *Client) Close() {
	if c.Client != nil {
		c.log.Info("Shutting down Redis client connection gracefully")
		_ = c.Client.Close()
	}
}

func (c *Client) Ping(ctx context.Context) error {
	if c.Client == nil {
		return fmt.Errorf("redis client not initialized")
	}
	return c.Client.Ping(ctx).Err()
}
