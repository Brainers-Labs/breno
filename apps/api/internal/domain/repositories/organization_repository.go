package repositories

import (
	"context"
	"company-brain/api/internal/domain/entities"
)

type OrganizationRepository interface {
	Create(ctx context.Context, org *entities.Organization) error
	GetByID(ctx context.Context, id string) (*entities.Organization, error)
	Update(ctx context.Context, org *entities.Organization) error
	Delete(ctx context.Context, id string) error
}
