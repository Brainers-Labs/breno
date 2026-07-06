package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/infrastructure/database/postgres/sql"
	appErrors "company-brain/api/internal/shared/errors"
	"github.com/jackc/pgx/v5"
)

type ConfigurationRepositoryImpl struct {
	client *Client
}

func NewConfigurationRepository(client *Client) repositories.ConfigurationRepository {
	return &ConfigurationRepositoryImpl{client: client}
}

func (r *ConfigurationRepositoryImpl) Set(ctx context.Context, config *entities.SystemConfig) error {
	config.UpdatedAt = time.Now()
	_, err := r.client.Pool.Exec(ctx, sql.ConfigSet, config.Key, config.Value, config.Description, config.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to set system configuration key: %w", err)
	}
	return nil
}

func (r *ConfigurationRepositoryImpl) Get(ctx context.Context, key string) (*entities.SystemConfig, error) {
	var config entities.SystemConfig
	err := r.client.Pool.QueryRow(ctx, sql.ConfigGet, key).Scan(
		&config.Key, &config.Value, &config.Description, &config.CreatedAt, &config.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, appErrors.ErrNotFound
		}
		return nil, fmt.Errorf("query system configuration key failed: %w", err)
	}
	return &config, nil
}
