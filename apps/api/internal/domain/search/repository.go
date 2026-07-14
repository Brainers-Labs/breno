package search

import "context"

type SearchRepository interface {
	SaveEmbedding(ctx context.Context, evidenceID string, embedding []float64, modelName, modelVersion string, dims int, runID string, docVer int) error
	SaveChunkEmbedding(ctx context.Context, evidenceID string, chunkIndex int, chunkText string, embedding []float64, modelName string) error
	GetEmbedding(ctx context.Context, evidenceID string) ([]float64, error)
	SaveHistory(ctx context.Context, entry *SearchHistoryEntry) error
	GetHistory(ctx context.Context, orgID string, limit int) ([]*SearchHistoryEntry, error)
	UpdateFeedback(ctx context.Context, orgID string, historyID string, feedback string) error
}
