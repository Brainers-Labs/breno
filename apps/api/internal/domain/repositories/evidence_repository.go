package repositories

import (
	"context"
	"company-brain/api/internal/domain/entities"
)

type EvidenceRepository interface {
	Create(ctx context.Context, evidence *entities.Evidence) error
	GetByID(ctx context.Context, id string) (*entities.Evidence, error)
	ListByDocument(ctx context.Context, docID string) ([]*entities.Evidence, error)
	Delete(ctx context.Context, id string) error
}
