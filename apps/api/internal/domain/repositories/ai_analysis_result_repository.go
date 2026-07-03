package repositories

import (
	"context"
	"company-brain/api/internal/domain/entities"
)

type AIAnalysisResultRepository interface {
	Upsert(ctx context.Context, r *entities.AIAnalysisResult) error
	GetByDocument(ctx context.Context, docID string) (*entities.AIAnalysisResult, error)
}
