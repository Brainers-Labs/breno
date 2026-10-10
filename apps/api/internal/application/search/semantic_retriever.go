package search

import (
	"company-brain/api/internal/domain/search"
	"context"
	"fmt"
)

type SemanticRetriever struct {
	embedder   search.EmbeddingProvider
	similarity search.SimilarityProvider
}

func NewSemanticRetriever(embedder search.EmbeddingProvider, similarity search.SimilarityProvider) *SemanticRetriever {
	return &SemanticRetriever{
		embedder:   embedder,
		similarity: similarity,
	}
}

func (r *SemanticRetriever) Retrieve(ctx context.Context, sq *search.StructuredQuery) ([]*search.RetrievalCandidate, error) {
	vector, err := r.embedder.GenerateEmbedding(ctx, sq.OriginalQuery)
	if err != nil {
		return nil, fmt.Errorf("failed to generate query vector: %w", err)
	}

	candidates, err := r.similarity.ComputeSimilarity(ctx, vector, sq.OrgID, sq.UserID, sq.RoleIDs, sq.Filters, sq.Limit)
	if err != nil {
		return nil, fmt.Errorf("failed similarity search retrieval: %w", err)
	}

	for _, c := range candidates {
		c.Method = "SEMANTIC"
	}

	return candidates, nil
}
