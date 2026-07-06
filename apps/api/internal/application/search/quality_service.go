package search

import (
	"context"
	"log/slog"
)

type QualityService struct {
	log *slog.Logger
}

func NewQualityService(log *slog.Logger) *QualityService {
	return &QualityService{log: log}
}

func (s *QualityService) LogQualityFeedback(ctx context.Context, historyID string, rating string) {
	s.log.Info("RAG quality feedback recorded",
		slog.String("history_id", historyID),
		slog.String("rating", rating),
	)
}
