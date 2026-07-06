package search

import (
	"context"
	"log/slog"
	"time"
)

type AnalyticsService struct {
	log *slog.Logger
}

func NewAnalyticsService(log *slog.Logger) *AnalyticsService {
	return &AnalyticsService{log: log}
}

func (s *AnalyticsService) LogSearchQuery(ctx context.Context, question string, latency time.Duration, chunksCount, entitiesCount int) {
	s.log.Info("RAG search query metrics",
		slog.String("question", question),
		slog.Duration("latency", latency),
		slog.Int("retrieved_chunks", chunksCount),
		slog.Int("retrieved_entities", entitiesCount),
	)
}
