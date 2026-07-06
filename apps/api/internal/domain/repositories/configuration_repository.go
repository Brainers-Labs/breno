package repositories

import (
	"company-brain/api/internal/domain/entities"
	"context"
)

type ConfigurationRepository interface {
	Set(ctx context.Context, config *entities.SystemConfig) error
	Get(ctx context.Context, key string) (*entities.SystemConfig, error)
}
