package search

import (
	"context"
	"sort"
	"time"
	"company-brain/api/internal/domain/search"
	"company-brain/api/internal/infrastructure/database/postgres"
)

type RankingService struct {
	client *postgres.Client
}

func NewRankingService(client *postgres.Client) *RankingService {
	return &RankingService{client: client}
}

func (s *RankingService) Rank(ctx context.Context, candidates []*search.RetrievalCandidate) ([]*search.RetrievalCandidate, error) {
	if len(candidates) == 0 {
		return candidates, nil
	}

	for _, c := range candidates {
		if c.DocumentID != "" {
			var createdAt time.Time
			query := `SELECT created_at FROM documents WHERE id = $1`
			err := s.client.Pool.QueryRow(ctx, query, c.DocumentID).Scan(&createdAt)
			if err == nil {
				days := time.Since(createdAt).Hours() / 24.0
				c.FreshnessScore = 1.0 / (1.0 + (days / 90.0))
			} else {
				c.FreshnessScore = 0.5
			}
		} else {
			c.FreshnessScore = 0.5
		}

		c.FinalScore = (c.SemanticScore * 0.40) +
			(c.KeywordScore * 0.20) +
			(c.GraphScore * 0.15) +
			(c.ConfidenceScore * 0.15) +
			(c.FreshnessScore * 0.10)
	}

	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].FinalScore > candidates[j].FinalScore
	})

	if len(candidates) > 15 {
		candidates = candidates[:15]
	}

	return candidates, nil
}
