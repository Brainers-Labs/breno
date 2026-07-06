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

type OrganizationRepositoryImpl struct {
	client *Client
}

func NewOrganizationRepository(client *Client) repositories.OrganizationRepository {
	return &OrganizationRepositoryImpl{client: client}
}

func (r *OrganizationRepositoryImpl) Create(ctx context.Context, org *entities.Organization) error {
	org.CreatedAt = time.Now()
	org.UpdatedAt = time.Now()

	err := r.client.Pool.QueryRow(ctx, sql.OrgInsert, org.ID, org.Name, org.CreatedAt, org.UpdatedAt).
		Scan(&org.ID, &org.CreatedAt, &org.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to create organization record: %w", err)
	}
	return nil
}

func (r *OrganizationRepositoryImpl) GetByID(ctx context.Context, id string) (*entities.Organization, error) {
	var org entities.Organization
	err := r.client.Pool.QueryRow(ctx, sql.OrgGetByID, id).
		Scan(&org.ID, &org.Name, &org.CreatedAt, &org.UpdatedAt, &org.DeletedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, appErrors.ErrNotFound
		}
		return nil, fmt.Errorf("query organization failed: %w", err)
	}
	return &org, nil
}

func (r *OrganizationRepositoryImpl) Update(ctx context.Context, org *entities.Organization) error {
	org.UpdatedAt = time.Now()
	cmdTag, err := r.client.Pool.Exec(ctx, sql.OrgUpdate, org.Name, org.UpdatedAt, org.ID)
	if err != nil {
		return fmt.Errorf("failed to update organization record: %w", err)
	}
	if cmdTag.RowsAffected() == 0 {
		return appErrors.ErrNotFound
	}
	return nil
}

func (r *OrganizationRepositoryImpl) Delete(ctx context.Context, id string) error {
	deletedAt := time.Now()
	cmdTag, err := r.client.Pool.Exec(ctx, sql.OrgDelete, deletedAt, id)
	if err != nil {
		return fmt.Errorf("failed to delete organization record: %w", err)
	}
	if cmdTag.RowsAffected() == 0 {
		return appErrors.ErrNotFound
	}
	return nil
}
