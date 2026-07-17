package repositories

import (
	"company-brain/api/internal/domain/entities"
	"context"
)

type AIAnalysisResultRepository interface {
	Upsert(ctx context.Context, r *entities.AIAnalysisResult) error
	GetByDocument(ctx context.Context, docID string) (*entities.AIAnalysisResult, error)
	// SummariesForDocs returns docID → summary for the given documents, so a
	// card list can be built in one query rather than one per card. Documents
	// with no analysis yet are simply absent.
	SummariesForDocs(ctx context.Context, docIDs []string) (map[string]string, error)
}
