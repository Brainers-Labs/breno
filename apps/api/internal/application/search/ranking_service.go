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
	fusion Fusion
	now    func() time.Time
}

func NewRankingService(client *postgres.Client) *RankingService {
	return &RankingService{client: client, now: time.Now}
}

// SetClock replaces the clock freshness is measured against. Production leaves
// it alone; the retrieval-quality gate pins it, because a corpus with fixed
// dates ranked against the wall clock gives different numbers on different days.
func (s *RankingService) SetClock(now func() time.Time) {
	if now != nil {
		s.now = now
	}
}

// SetFusion switches how the arms' contributions become FinalScore. Unset means
// FusionWeights, the coefficients above; FusionRRF uses the fusion the retriever
// already computed and keeps freshness as the tie-break (8C).
func (s *RankingService) SetFusion(f Fusion) { s.fusion = f }

// Fusion reports how this service combines the arms. The answer path needs it
// to know which scale FinalScore is on, since the evidence floor is only
// meaningful in the units the fusion produced. Set once at bootstrap and never
// mutated afterwards, so reading it here races with nothing.
func (s *RankingService) Fusion() Fusion { return s.fusion }

// rrfFreshnessTieBreak is how much freshness is allowed to matter once fusion
// has decided. It is deliberately smaller than the smallest gap two different
// fusion scores can have — 1/61 - 1/62 ≈ 2.6e-4 at k=60 — so it orders
// candidates that fused identically and can never overturn one that fused
// higher. Freshness is a tie-breaker here, not a weight.
const rrfFreshnessTieBreak = 1e-4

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

	// Fusion by rank only applies when the retriever actually produced one. A
	// caller that hands us candidates from elsewhere (a test, a future arm)
	// leaves every RRFScore at zero, and ordering those by zero-plus-freshness
	// would silently discard the weights that still describe them.
	useRRF := s.fusion.UsesRRF()
	if useRRF {
		useRRF = false
		for _, c := range candidates {
			if c.RRFScore > 0 {
				useRRF = true
				break
			}
		}
	}

	for _, c := range candidates {
		if createdAt, ok := createdDates[c.DocumentID]; ok {
			days := s.now().Sub(createdAt).Hours() / 24.0
			c.FreshnessScore = 1.0 / (1.0 + (days / 90.0))
		} else {
			c.FreshnessScore = 0.5
		}
		applyScore(c, useRRF)
	}

	// Stable, with the chunk id as the tie-break: candidates arrive in the order
	// the arms returned them, which is not fixed, and an unstable sort on equal
	// scores would make the same query rank the same passages differently.
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].FinalScore != candidates[j].FinalScore {
			return candidates[i].FinalScore > candidates[j].FinalScore
		}
		return candidates[i].ChunkID < candidates[j].ChunkID
	})

	if len(candidates) > 15 {
		candidates = candidates[:15]
	}

	return candidates, nil
}

// applyScore turns a candidate's arm scores into its FinalScore.
//
// The content-length factor applies under both fusions: a candidate's value is
// bounded by what it can ground, and bare graph triples (~40 chars) were
// outranking full passages on structural score alone — the G1 eval's diagnosed
// hit@3 regression. Scale: 0.5 at zero length → 1.0 at 240+ chars, so short
// candidates stay present but stop crowding. Rank fusion says which rows the
// arms agree on, not how much text each can ground an answer with.
func applyScore(c *search.RetrievalCandidate, useRRF bool) {
	if useRRF {
		c.FinalScore = c.RRFScore + rrfFreshnessTieBreak*c.FreshnessScore
	} else {
		c.FinalScore = (c.SemanticScore * 0.40) +
			(c.KeywordScore * 0.20) +
			(c.GraphScore * 0.15) +
			(c.ConfidenceScore * 0.15) +
			(c.FreshnessScore * 0.10)
	}
	if n := len(c.Text); n < 240 {
		c.FinalScore *= 0.5 + 0.5*float64(n)/240.0
	}
}
