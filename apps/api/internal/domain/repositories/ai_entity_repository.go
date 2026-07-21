package repositories

import (
	"company-brain/api/internal/domain/entities"
	"context"
)

type AIEntityRepository interface {
	Create(ctx context.Context, e *entities.AIEntity) error
	ListByDocument(ctx context.Context, docID string) ([]*entities.AIEntity, error)
	ListByJob(ctx context.Context, jobID string) ([]*entities.AIEntity, error)
	DeleteByDocument(ctx context.Context, docID string) error
	// CountsForDocs returns docID → extracted-entity count for the given
	// documents — the Library card list's "connection count" sort axis,
	// batched the same way SummariesForDocs/WordCountsForDocs are.
	CountsForDocs(ctx context.Context, docIDs []string) (map[string]int, error)
}
