package graph

import (
	"context"
	"time"

	"company-brain/api/internal/domain/graph"
	"github.com/google/uuid"
)

// DecisionConfidenceSource reports the org's average answer/decision
// confidence (0..1), derived from the trust engine's real query metrics. Orgs
// with no measured queries must return 0, not a fabricated high value.
type DecisionConfidenceSource interface {
	OrgDecisionConfidence(ctx context.Context) (float64, error)
}

// ComplianceSource reports the org's policy compliance rate (0..1), derived
// from real governance policy evaluations. Orgs with no evaluations return 0.
type ComplianceSource interface {
	OrgComplianceRate(ctx context.Context) (float64, error)
}

type TwinService struct {
	repo graph.Repository
	// Optional real sources for the graph health score. When unset (or when
	// they error), the corresponding sub-metric is reported as 0 — an honest
	// "not yet measured" rather than a fabricated constant.
	decisionSrc   DecisionConfidenceSource
	complianceSrc ComplianceSource
}

func NewTwinService(repo graph.Repository) *TwinService {
	return &TwinService{repo: repo}
}

// SetDecisionConfidenceSource wires the trust engine (or any real source) that
// supplies the decision_confidence sub-metric of the graph health score.
func (s *TwinService) SetDecisionConfidenceSource(src DecisionConfidenceSource) {
	s.decisionSrc = src
}

// SetComplianceSource wires the governance policy engine (or any real source)
// that supplies the compliance_rate sub-metric of the graph health score.
func (s *TwinService) SetComplianceSource(src ComplianceSource) {
	s.complianceSrc = src
}

func (s *TwinService) GetBlastRadius(ctx context.Context, id string) (*graph.BlastRadius, error) {
	return s.repo.GetBlastRadius(ctx, id)
}

func (s *TwinService) GetGraphDiff(ctx context.Context, orgID string, from, to time.Time) (*graph.GraphDiff, error) {
	return s.repo.GetGraphDiff(ctx, orgID, from, to)
}

func (s *TwinService) GetTemporalTimeline(ctx context.Context, id string) ([]*graph.Entity, error) {
	return s.repo.GetTemporalTimeline(ctx, id)
}

func (s *TwinService) GetNodePath(ctx context.Context, fromID, toID string) ([]*graph.Entity, []*graph.Relationship, error) {
	return s.repo.GetNodePath(ctx, fromID, toID)
}

func (s *TwinService) QuerySemanticGraph(ctx context.Context, query string) (string, error) {
	return s.repo.QuerySemanticGraph(ctx, query)
}

// CalculateHealthScore derives the org's graph health from real, org-scoped
// data. Every sub-metric collapses to 0 for an empty org so a fresh org with
// no entities or documents scores near 0 — never the flat ~90 the previous
// hardcoded implementation produced regardless of data (see the audit ban on
// fabricated metrics, e.g. H3.4 / P2.6).
func (s *TwinService) CalculateHealthScore(ctx context.Context, orgID uuid.UUID) (*graph.GraphHealthScore, error) {
	stats, err := s.repo.GetStatistics(ctx)
	if err != nil {
		// On a stats failure we cannot honestly score the org. Rather than
		// substitute fabricated numbers, treat everything as unmeasured (0).
		stats = &graph.Statistics{}
	}

	// Knowledge density: relationships per entity, capped at 1.0. 0 when the
	// org has no entities.
	knowledgeDensity := 0.0
	if stats.TotalEntities > 0 {
		knowledgeDensity = float64(stats.TotalRelationships) / float64(stats.TotalEntities)
		if knowledgeDensity > 1.0 {
			knowledgeDensity = 1.0
		}
	}

	// Documentation coverage: how well entities are grounded in source
	// documents, from the average number of evidence (SUPPORTED_BY) links per
	// entity, capped at 1.0. Requires both entities and processed documents;
	// 0 otherwise.
	docCoverage := 0.0
	if stats.TotalEntities > 0 && stats.DocumentsProcessed > 0 {
		docCoverage = stats.AverageEvidencePerNode
		if docCoverage > 1.0 {
			docCoverage = 1.0
		}
	}

	// Freshness: fraction of entities updated within the freshness window,
	// computed from real entity updated_at timestamps. 0 for an empty org.
	freshness, err := s.repo.GetKnowledgeFreshness(ctx)
	if err != nil {
		freshness = 0.0
	}

	// Decision confidence: the org's real answer/decision confidence from the
	// trust engine (1 - hallucination rate over answered queries). 0 when no
	// source is wired or the org has no measured queries.
	decisionConfidence := 0.0
	if s.decisionSrc != nil {
		if v, srcErr := s.decisionSrc.OrgDecisionConfidence(ctx); srcErr == nil {
			decisionConfidence = clamp01(v)
		}
	}

	// Compliance rate: the fraction of the org's real governance policy
	// evaluations that were not denied. 0 when no source is wired or the org
	// has no evaluations.
	complianceRate := 0.0
	if s.complianceSrc != nil {
		if v, srcErr := s.complianceSrc.OrgComplianceRate(ctx); srcErr == nil {
			complianceRate = clamp01(v)
		}
	}

	overall := (knowledgeDensity + docCoverage + freshness + decisionConfidence + complianceRate) / 5.0 * 100.0

	score := &graph.GraphHealthScore{
		ID:                 uuid.New(),
		OrgID:              orgID,
		KnowledgeDensity:   knowledgeDensity,
		DocCoverage:        docCoverage,
		Freshness:          freshness,
		DecisionConfidence: decisionConfidence,
		ComplianceRate:     complianceRate,
		OverallScore:       overall,
		CalculatedAt:       time.Now(),
	}

	_ = s.repo.SaveHealthScore(ctx, score)
	return score, nil
}

// GetHealthScoreHistory returns the org's recent health scores oldest-first
// for the knowledge-health trend chart.
func (s *TwinService) GetHealthScoreHistory(ctx context.Context, orgID uuid.UUID, limit int) ([]*graph.GraphHealthScore, error) {
	return s.repo.GetHealthScoreHistory(ctx, orgID.String(), limit)
}

func (s *TwinService) CacheGDSRun(ctx context.Context, orgID uuid.UUID) error {
	results, err := s.repo.RunGraphAlgorithms(ctx, orgID.String())
	if err != nil {
		return err
	}

	var metrics []*graph.NodeMetric
	for nodeID, r := range results {
		metrics = append(metrics, &graph.NodeMetric{
			ID:           uuid.New(),
			OrgID:        orgID,
			NodeID:       nodeID,
			PageRank:     r.PageRank,
			Betweenness:  r.Betweenness,
			Community:    r.Community,
			Degree:       r.Degree,
			CalculatedAt: time.Now(),
		})
	}

	return s.repo.SaveMetricsCache(ctx, metrics)
}

func (s *TwinService) GetMetricsCache(ctx context.Context, orgID string) ([]*graph.NodeMetric, error) {
	return s.repo.GetMetricsCache(ctx, orgID)
}

// clamp01 bounds a sub-metric to the [0,1] range so a misbehaving source
// cannot push the overall health score outside 0..100.
func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
