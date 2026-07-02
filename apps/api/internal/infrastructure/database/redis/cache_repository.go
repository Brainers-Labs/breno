package redis

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"company-brain/api/internal/domain/repositories"
)

type CacheRepositoryImpl struct {
	client *Client
}

func NewCacheRepository(client *Client) repositories.CacheRepository {
	return &CacheRepositoryImpl{client: client}
}

func (r *CacheRepositoryImpl) makeKey(namespace, key string) string {
	// Dynamically map namespace string definitions to central keys builders
	switch namespace {
	case "documents":
		return KeyDocument(key)
	case "graph":
		return KeyGraph(key)
	case "search":
		return KeySearch(key)
	case "ai":
		return KeyAI(key)
	case "jobs":
		return KeyJob(key)
	case "config":
		return KeyConfig(key)
	default:
		return fmt.Sprintf("cb:%s:%s", namespace, key)
	}
}

func (r *CacheRepositoryImpl) Set(ctx context.Context, namespace, key, value string, ttl time.Duration) error {
	fullKey := r.makeKey(namespace, key)
	err := r.client.Client.Set(ctx, fullKey, value, ttl).Err()
	if err != nil {
		return fmt.Errorf("failed to write key to redis: %w", err)
	}
	return nil
}

func (r *CacheRepositoryImpl) Get(ctx context.Context, namespace, key string) (string, error) {
	fullKey := r.makeKey(namespace, key)
	val, err := r.client.Client.Get(ctx, fullKey).Result()
	if err != nil {
		if err == redis.Nil {
			return "", nil // cache miss returns empty string without error
		}
		return "", fmt.Errorf("failed to fetch key from redis: %w", err)
	}
	return val, nil
}

func (r *CacheRepositoryImpl) Delete(ctx context.Context, namespace, key string) error {
	fullKey := r.makeKey(namespace, key)
	err := r.client.Client.Del(ctx, fullKey).Err()
	if err != nil {
		return fmt.Errorf("failed to delete key from redis: %w", err)
	}
	return nil
}

func (r *CacheRepositoryImpl) ClearNamespace(ctx context.Context, namespace string) error {
	pattern := fmt.Sprintf("cb:%s:*", namespace)
	
	// Scan and delete matching keys sequentially to avoid blocking Redis event loop
	var cursor uint64
	for {
		keys, nextCursor, err := r.client.Client.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return fmt.Errorf("failed scanning keys in redis: %w", err)
		}
		
		if len(keys) > 0 {
			if err := r.client.Client.Del(ctx, keys...).Err(); err != nil {
				return fmt.Errorf("failed clearing keys: %w", err)
			}
		}
		
		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}
	return nil
}
