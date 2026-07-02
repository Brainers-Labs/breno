package repositories

import (
	"context"
	"company-brain/api/internal/domain/entities"
)

type ConfigurationRepository interface {
	Set(ctx context.Context, config *entities.SystemConfig) error
	Get(ctx context.Context, key string) (*entities.SystemConfig, error)
}
