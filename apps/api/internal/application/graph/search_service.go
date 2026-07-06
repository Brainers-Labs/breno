package graph

import (
	"company-brain/api/internal/domain/graph"
	"context"
)

type SearchService struct {
	repo graph.Repository
}

func NewSearchService(repo graph.Repository) *SearchService {
	return &SearchService{repo: repo}
}

func (s *SearchService) Search(ctx context.Context, query string, types []string, limit, offset int) ([]*graph.Entity, error) {
	if limit <= 0 {
		limit = 200 // CTO default limit limit to guard canvas rendering sizes
	}
	return s.repo.Search(ctx, query, types, limit, offset)
}
