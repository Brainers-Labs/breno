package search

import (
	"company-brain/api/internal/domain/search"
	"company-brain/api/internal/infrastructure/database/postgres"
	"context"
	"sort"
	"time"
)

type RankingService struct {
	client *postgres.Client
}

func NewRankingService(client *postgres.Client) *RankingService {
	return &RankingService{client: client}
}

func (s *RankingService) Rank(ctx context.Context, orgID string, candidates []*search.RetrievalCandidate) ([]*search.RetrievalCandidate, error) {
	if len(candidates) == 0 {
		return candidates, nil
	}

	docIDs := make([]string, 0, len(candidates))
	seen := make(map[string]struct{}, len(candidates))
	for _, c := range candidates {
		if c.DocumentID == "" {
			continue
		}
		if _, ok := seen[c.DocumentID]; !ok {
			seen[c.DocumentID] = struct{}{}
			docIDs = append(docIDs, c.DocumentID)
		}
	}

	createdDates := make(map[string]time.Time, len(docIDs))
	if len(docIDs) > 0 {
		query := `SELECT id, created_at FROM documents WHERE id = ANY($1) AND org_id = $2 AND deleted_at IS NULL`
		rows, err := s.client.Pool.Query(ctx, query, docIDs, orgID)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var id string
				var createdAt time.Time
				if rows.Scan(&id, &createdAt) == nil {
					createdDates[id] = createdAt
				}
			}
		}
	}

	for _, c := range candidates {
		if createdAt, ok := createdDates[c.DocumentID]; ok {
			days := time.Since(createdAt).Hours() / 24.0
			c.FreshnessScore = 1.0 / (1.0 + (days / 90.0))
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
