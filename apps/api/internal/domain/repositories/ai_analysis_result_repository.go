package repositories

import (
	"company-brain/api/internal/domain/entities"
	"context"
)

type AIAnalysisResultRepository interface {
	Upsert(ctx context.Context, r *entities.AIAnalysisResult) error
	GetByDocument(ctx context.Context, docID string) (*entities.AIAnalysisResult, error)
}
