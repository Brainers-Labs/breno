package search

import (
	"context"
	"testing"
	"company-brain/api/internal/domain/search"
)

func TestRankingService_Rank(t *testing.T) {
	s := NewRankingService(nil)

	candidates := []*search.RetrievalCandidate{
		{
			ChunkID:         "chunk-1",
			Text:            "text 1",
			SemanticScore:   0.8,
			KeywordScore:    0.5,
			GraphScore:      0.4,
			ConfidenceScore: 0.9,
		},
		{
			ChunkID:         "chunk-2",
			Text:            "text 2",
			SemanticScore:   0.9,
			KeywordScore:    0.9,
			GraphScore:      0.8,
			ConfidenceScore: 0.9,
		},
	}

	ranked, err := s.Rank(context.Background(), candidates)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	if len(ranked) != 2 {
		t.Fatalf("expected 2 ranked candidates, got: %d", len(ranked))
	}

	if ranked[0].ChunkID != "chunk-2" {
		t.Errorf("expected chunk-2 to be ranked first, got: %s", ranked[0].ChunkID)
	}
}
