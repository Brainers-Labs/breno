package repositories

import (
	"time"

	"company-brain/api/internal/domain/entities"
	"context"
)

type AIRelationshipRepository interface {
	Create(ctx context.Context, r *entities.AIRelationship) error
	ListByDocument(ctx context.Context, docID string) ([]*entities.AIRelationship, error)
	// ListValidAt returns the org's relationships whose validity interval
	// contains t (036 temporal edges): valid_from <= t AND (valid_to IS NULL OR valid_to > t).
	ListValidAt(ctx context.Context, orgID string, t time.Time, limit int) ([]*entities.AIRelationship, error)
	DeleteByDocument(ctx context.Context, docID string) error
}
