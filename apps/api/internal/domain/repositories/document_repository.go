package repositories

import (
	"context"
	"company-brain/api/internal/domain/entities"
)

type DocumentRepository interface {
	Create(ctx context.Context, doc *entities.Document) error
	GetByID(ctx context.Context, id string) (*entities.Document, error)
	GetByHash(ctx context.Context, hash string) (*entities.Document, error)
	ListByOrg(ctx context.Context, orgID string) ([]*entities.Document, error)
	// ListByOrgPaginated prepares cursor-based pagination stubs
	ListByOrgPaginated(ctx context.Context, orgID string, cursor string, limit int) ([]*entities.Document, string, error)
	Update(ctx context.Context, doc *entities.Document) error
	Delete(ctx context.Context, id string) error
}
