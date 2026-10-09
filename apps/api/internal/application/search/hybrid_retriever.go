package search

import (
	"company-brain/api/internal/domain/search"
	"context"
	"log/slog"
)

type HybridRetriever struct {
	keyword  *KeywordRetriever
	semantic *SemanticRetriever
	graph    *GraphRetriever
	metadata *MetadataRetriever
	log      *slog.Logger
	fusion   Fusion
}

// SetLogger enables loud degradation logging (a silently-missing retrieval
// arm changes answers and even flips refusals — it must never be invisible).
func (r *HybridRetriever) SetLogger(l *slog.Logger) { r.log = l }

// SetFusion switches how the arms are combined. Unset means FusionWeights.
func (r *HybridRetriever) SetFusion(f Fusion) { r.fusion = f }

func (r *HybridRetriever) warn(msg string, err error) {
	if r.log != nil {
		r.log.Warn(msg, "error", err)
	}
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

	// Each arm's list is kept separate and in its own order, not flattened on
	// arrival: both fusion modes need to know where an arm placed a row, and
	// flattening first is what forces a weighted sum in the first place.
	var arms [][]*search.RetrievalCandidate
	keep := func(candidates []*search.RetrievalCandidate) {
		arms = append(arms, candidates)
	}

	// Each arm degrades independently, but NEVER silently: a missing arm
	// changes scores enough to flip the evidence-first refusal (observed as
	// run-to-run refusal variance in the G3 A/B before this logging existed).

	// 1. Keyword Retrieval
	if kCandidates, err := r.keyword.Retrieve(ctx, sq); err == nil {
		keep(kCandidates)
	} else {
		r.warn("keyword retrieval degraded", err)
	}

	// 2. Semantic Vector Retrieval — the embedding call is idempotent and
	// transient provider timeouts are the dominant failure, so retry once.
	sCandidates, err := r.semantic.Retrieve(ctx, sq)
	if err != nil {
		r.warn("semantic retrieval failed — retrying once", err)
		sCandidates, err = r.semantic.Retrieve(ctx, sq)
	}
	if err == nil {
		keep(sCandidates)
	} else {
		r.warn("semantic retrieval degraded after retry — lexical/graph only", err)
	}

	// 3. Graph Neighborhood Retrieval
	if gCandidates, err := r.graph.Retrieve(ctx, sq); err == nil {
		keep(gCandidates)
	} else {
		r.warn("graph retrieval degraded", err)
	}

	// 4. Metadata Lookup
	if mCandidates, err := r.metadata.Retrieve(ctx, sq); err == nil {
		keep(mCandidates)
	} else {
		r.warn("metadata retrieval degraded", err)
	}

	// Deduplicate candidates and merge scores
	mergedMap := make(map[string]*search.RetrievalCandidate)
	var merged []*search.RetrievalCandidate
	for _, candidates := range arms {
		for _, c := range candidates {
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
				merged = append(merged, c)
			}
		}
	}

	if r.fusion.UsesRRF() {
		applyRRF(mergedMap, arms, r.fusion.K)
	}

	result := merged

	// A per-card chat (Personal Edition) scopes retrieval to one document —
	// every arm above already ran org/space-scoped, so this is a plain
	// post-filter rather than a fifth retrieval path.
	if docID := sq.Metadata["document_id"]; docID != "" {
		scoped := result[:0]
		for _, c := range result {
			if c.DocumentID == docID {
				scoped = append(scoped, c)
			}
		}
		result = scoped
	}

	return result, nil
}
