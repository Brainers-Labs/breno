package search

import (
	"context"
	"fmt"
	"company-brain/api/internal/domain/search"
)

type EmbeddingService struct {
	repo     search.SearchRepository
	provider search.EmbeddingProvider
}

func NewEmbeddingService(repo search.SearchRepository, provider search.EmbeddingProvider) *EmbeddingService {
	return &EmbeddingService{
		repo:     repo,
		provider: provider,
	}
}

func (s *EmbeddingService) IndexEvidence(ctx context.Context, evidenceID string, text string, runID string, docVer int) error {
	vector, err := s.provider.GenerateEmbedding(ctx, text)
	if err != nil {
		return fmt.Errorf("failed to generate embedding: %w", err)
	}

	err = s.repo.SaveEmbedding(
		ctx,
		evidenceID,
		vector,
		s.provider.Name(),
		s.provider.Version(),
		s.provider.Dimensions(),
		runID,
		docVer,
	)
	if err != nil {
		return fmt.Errorf("failed to save embedding: %w", err)
	}

	return nil
}
