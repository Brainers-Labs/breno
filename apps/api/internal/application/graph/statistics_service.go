package graph

import (
	"company-brain/api/internal/domain/graph"
	"context"
)

type StatisticsService struct {
	repo graph.Repository
}

func NewStatisticsService(repo graph.Repository) *StatisticsService {
	return &StatisticsService{repo: repo}
}

func (s *StatisticsService) GetStatistics(ctx context.Context) (*graph.Statistics, error) {
	return s.repo.GetStatistics(ctx)
}

func (s *StatisticsService) GetEntityDistribution(ctx context.Context) ([]graph.EntityTypeCount, error) {
	return s.repo.GetEntityTypeDistribution(ctx)
}
