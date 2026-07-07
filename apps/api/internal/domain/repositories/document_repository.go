package repositories

import (
	"company-brain/api/internal/domain/entities"
	"context"
)

type DocumentRepository interface {
	Create(ctx context.Context, doc *entities.Document) error
	// GetByID is unscoped and reserved for internal pipeline use; HTTP
	// handlers must use GetByIDForOrg so tenants cannot read across orgs.
	GetByID(ctx context.Context, id string) (*entities.Document, error)
	GetByIDForOrg(ctx context.Context, id string, orgID string) (*entities.Document, error)
	GetByHash(ctx context.Context, hash string) (*entities.Document, error)
	ListByOrg(ctx context.Context, orgID string) ([]*entities.Document, error)
	// ListByOrgPage returns a bounded page (limit/offset) at the DB level.
	ListByOrgPage(ctx context.Context, orgID string, limit, offset int) ([]*entities.Document, error)
	// ListByOrgPaginated prepares cursor-based pagination stubs
	ListByOrgPaginated(ctx context.Context, orgID string, cursor string, limit int) ([]*entities.Document, string, error)
	Update(ctx context.Context, doc *entities.Document) error
	Delete(ctx context.Context, id string) error
}
