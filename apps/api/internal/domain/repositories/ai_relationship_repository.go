package repositories

import (
	"context"
	"company-brain/api/internal/domain/entities"
)

type AIRelationshipRepository interface {
	Create(ctx context.Context, r *entities.AIRelationship) error
	ListByDocument(ctx context.Context, docID string) ([]*entities.AIRelationship, error)
	DeleteByDocument(ctx context.Context, docID string) error
}
