package repositories

import (
	"context"
	"time"
)

type CacheRepository interface {
	Set(ctx context.Context, namespace, key, value string, ttl time.Duration) error
	Get(ctx context.Context, namespace, key string) (string, error)
	Delete(ctx context.Context, namespace, key string) error
	ClearNamespace(ctx context.Context, namespace string) error
}
