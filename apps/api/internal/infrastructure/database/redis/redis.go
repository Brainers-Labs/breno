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
		rdb.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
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

// DeleteByPrefix removes every key under a prefix and reports how many went.
//
// It walks the keyspace with SCAN rather than KEYS: KEYS holds the whole
// server for the duration of the call, which on a deletion path would stall
// every other tenant's traffic. This runs once per erased workspace, and its
// callers retry it — a key that survives one sweep is gone on the next.
func (c *Client) DeleteByPrefix(ctx context.Context, prefix string) (int64, error) {
	if c == nil || c.Client == nil {
		return 0, nil
	}
	var (
		cursor  uint64
		deleted int64
	)
	for {
		keys, next, err := c.Client.Scan(ctx, cursor, prefix+"*", 256).Result()
		if err != nil {
			return deleted, fmt.Errorf("redis: scan %q: %w", prefix, err)
		}
		if len(keys) > 0 {
			n, err := c.Client.Del(ctx, keys...).Result()
			deleted += n
			if err != nil {
				return deleted, fmt.Errorf("redis: delete %q: %w", prefix, err)
			}
		}
		cursor = next
		if cursor == 0 {
			return deleted, nil
		}
	}
}
