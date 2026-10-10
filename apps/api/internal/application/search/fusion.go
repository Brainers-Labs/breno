package search

import "company-brain/api/internal/domain/search"

// Fusion selects how the retrieval arms' rankings are combined into one order.
//
// Two modes exist because the choice is an empirical question, not a matter of
// taste: "weights" sums the arms' scores with fixed coefficients, "rrf" uses
// reciprocal-rank fusion, which needs no coefficients and cannot be dominated
// by one arm whose scores happen to run on a larger scale. The eval set decides
// (8D); until it does, "weights" is the default, so shipping this file changes
// no answer.
type Fusion struct {
	// Mode is "weights" (default) or "rrf". Anything else is "weights" — an
	// unknown value must not silently pick a behaviour nobody chose.
	Mode string
	// K is the RRF constant. 60 is the value from the original TREC work and
	// what the implementation guide pins; it damps the difference between the
	// top few positions so one arm's #1 cannot outvote three arms agreeing.
	K float64
}

// FusionWeights and FusionRRF are the two modes by name.
const (
	FusionWeights = "weights"
	FusionRRF     = "rrf"
)

// DefaultRRFK is the RRF constant used when none is configured.
const DefaultRRFK = 60

// ParseFusion builds a Fusion from configuration. An empty or unrecognised mode
// falls back to weights; a non-positive k falls back to 60.
func ParseFusion(mode string, k float64) Fusion {
	if mode != FusionRRF {
		return Fusion{Mode: FusionWeights}
	}
	if k <= 0 {
		k = DefaultRRFK
	}
	return Fusion{Mode: FusionRRF, K: k}
}

// UsesRRF reports whether this configuration fuses by rank.
func (f Fusion) UsesRRF() bool { return f.Mode == FusionRRF }

// applyRRF stamps each merged candidate with the reciprocal-rank fusion of the
// positions the arms gave it: Σ 1/(k + rank) over the arms that returned it,
// where rank is its position in that arm's own order (1-based, best first).
//
// Scoring by position rather than by value is the point: the arms' scores are
// not comparable — ts_rank_cd, cosine similarity and a graph confidence happen
// to share a 0..1 range today, but their distributions do not — so a weighted
// sum quietly lets whichever arm separates its candidates most decide the
// order. A rank is comparable by construction.
//
// An arm that returns the same chunk more than once (the graph arm does: one
// evidence row can support several triples) counts once, at its best position.
func applyRRF(merged map[string]*search.RetrievalCandidate, arms [][]*search.RetrievalCandidate, k float64) {
	if k <= 0 {
		k = DefaultRRFK
	}
	seen := make(map[string]bool, len(merged))
	for _, arm := range arms {
		clear(seen)
		rank := 0
		for _, c := range arm {
			if seen[c.ChunkID] {
				continue
			}
			seen[c.ChunkID] = true
			rank++
			if m, ok := merged[c.ChunkID]; ok {
				m.RRFScore += 1 / (k + float64(rank))
			}
		}
	}
}
