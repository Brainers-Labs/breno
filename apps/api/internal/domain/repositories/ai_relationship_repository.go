package repositories

import (
	"company-brain/api/internal/domain/entities"
	"context"
)

type AIRelationshipRepository interface {
	Create(ctx context.Context, r *entities.AIRelationship) error
	ListByDocument(ctx context.Context, docID string) ([]*entities.AIRelationship, error)
	DeleteByDocument(ctx context.Context, docID string) error
}
