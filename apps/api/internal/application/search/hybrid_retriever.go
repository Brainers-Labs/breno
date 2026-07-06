package search

import (
	"context"
	"company-brain/api/internal/domain/search"
)

type HybridRetriever struct {
	keyword  *KeywordRetriever
	semantic *SemanticRetriever
	graph    *GraphRetriever
	metadata *MetadataRetriever
}

func NewHybridRetriever(
	keyword *KeywordRetriever,
	semantic *SemanticRetriever,
	graph *GraphRetriever,
	metadata *MetadataRetriever,
) *HybridRetriever {
	return &HybridRetriever{
		keyword:  keyword,
		semantic: semantic,
		graph:    graph,
		metadata: metadata,
	}
}

func (r *HybridRetriever) Retrieve(ctx context.Context, sq *search.StructuredQuery) ([]*search.RetrievalCandidate, error) {
	// Enforce strict limits at retrieval boundary: top 10 for each pipeline
	sq.Limit = 10

	var allCandidates []*search.RetrievalCandidate

	// 1. Keyword Retrieval
	if kCandidates, err := r.keyword.Retrieve(ctx, sq); err == nil {
		allCandidates = append(allCandidates, kCandidates...)
	}

	// 2. Semantic Vector Retrieval
	if sCandidates, err := r.semantic.Retrieve(ctx, sq); err == nil {
		allCandidates = append(allCandidates, sCandidates...)
	}

	// 3. Graph Neighborhood Retrieval
	if gCandidates, err := r.graph.Retrieve(ctx, sq); err == nil {
		allCandidates = append(allCandidates, gCandidates...)
	}

	// 4. Metadata Lookup
	if mCandidates, err := r.metadata.Retrieve(ctx, sq); err == nil {
		allCandidates = append(allCandidates, mCandidates...)
	}

	// Deduplicate candidates and merge scores
	mergedMap := make(map[string]*search.RetrievalCandidate)
	for _, c := range allCandidates {
		// Group by ChunkID
		if existing, exists := mergedMap[c.ChunkID]; exists {
			if c.Method == "SEMANTIC" {
				existing.SemanticScore = c.SemanticScore
				existing.Method = "HYBRID"
			}
			if c.Method == "KEYWORD" {
				existing.KeywordScore = c.KeywordScore
				existing.Method = "HYBRID"
			}
			if c.Method == "GRAPH" {
				existing.GraphScore = c.GraphScore
				existing.Method = "HYBRID"
			}
		} else {
			mergedMap[c.ChunkID] = c
		}
	}

	var result []*search.RetrievalCandidate
	for _, c := range mergedMap {
		result = append(result, c)
	}

	return result, nil
}
