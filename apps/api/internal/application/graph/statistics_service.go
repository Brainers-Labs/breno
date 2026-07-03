package graph

import (
	"context"
	"company-brain/api/internal/domain/graph"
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
