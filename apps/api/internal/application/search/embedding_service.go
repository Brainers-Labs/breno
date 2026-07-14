package search

import (
	"company-brain/api/internal/domain/search"
	"context"
	"fmt"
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

// IndexEvidenceChunk embeds ONE chunk of an evidence row (034). Chunks fit
// the embedding model's input cap (whole documents often don't) and retrieval
// returns the matching passage instead of the entire document.
func (s *EmbeddingService) IndexEvidenceChunk(ctx context.Context, evidenceID string, chunkIndex int, chunkText string) error {
	vector, err := s.provider.GenerateEmbedding(ctx, chunkText)
	if err != nil {
		return fmt.Errorf("failed to generate chunk embedding: %w", err)
	}
	if err := s.repo.SaveChunkEmbedding(ctx, evidenceID, chunkIndex, chunkText, vector, s.provider.Name()); err != nil {
		return fmt.Errorf("failed to save chunk embedding: %w", err)
	}
	return nil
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
