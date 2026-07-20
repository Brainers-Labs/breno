package graph

import (
	"context"
	"errors"
	"testing"
	"time"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/graph"
	"github.com/google/uuid"
)

var errStub = errors.New("stub source failure")

type mockGraphRepo struct {
	savedScores  []*graph.GraphHealthScore
	savedMetrics []*graph.NodeMetric
	// stats/freshness let a test drive the health score off specific data.
	// When stats is nil a populated default is returned.
	stats        *graph.Statistics
	freshness    float64
	distribution []graph.EntityTypeCount
	history      []*graph.GraphHealthScore
}

func (m *mockGraphRepo) SyncDocument(ctx context.Context, doc *entities.Document) error { return nil }
func (m *mockGraphRepo) SyncEntities(ctx context.Context, version *graph.ProjectionVersion, entities []*entities.AIEntity) error {
	return nil
}
func (m *mockGraphRepo) SyncRelationships(ctx context.Context, version *graph.ProjectionVersion, rels []*entities.AIRelationship) error {
	return nil
}
func (m *mockGraphRepo) GetNodes(ctx context.Context, filters map[string]interface{}, limit, offset int) ([]*graph.Entity, error) {
	return nil, nil
}
func (m *mockGraphRepo) GetEdges(ctx context.Context, limit, offset int) ([]*graph.Relationship, error) {
	return nil, nil
}
func (m *mockGraphRepo) GetNodeByID(ctx context.Context, id string) (*graph.Entity, error) {
	return nil, nil
}
func (m *mockGraphRepo) GetNodeRelationships(ctx context.Context, id string) ([]*graph.Relationship, error) {
	return nil, nil
}
func (m *mockGraphRepo) GetNodeEvidence(ctx context.Context, id string) ([]*graph.Evidence, error) {
	return nil, nil
}
func (m *mockGraphRepo) GetDocumentEntities(ctx context.Context, docID string) ([]*graph.Entity, error) {
	return nil, nil
}
func (m *mockGraphRepo) Search(ctx context.Context, query string, types []string, limit, offset int) ([]*graph.Entity, error) {
	return nil, nil
}
func (m *mockGraphRepo) GetStatistics(ctx context.Context) (*graph.Statistics, error) {
	if m.stats != nil {
		return m.stats, nil
	}
	return &graph.Statistics{
		TotalEntities:          10,
		TotalRelationships:     20,
		AverageNodeDegree:      4.0,
		DocumentsProcessed:     5,
		AverageEvidencePerNode: 1.0,
	}, nil
}
func (m *mockGraphRepo) GetKnowledgeFreshness(ctx context.Context) (float64, error) {
	return m.freshness, nil
}
func (m *mockGraphRepo) GetEntityTypeDistribution(ctx context.Context) ([]graph.EntityTypeCount, error) {
	return m.distribution, nil
}
func (m *mockGraphRepo) GetHealthScoreHistory(ctx context.Context, orgID string, limit int) ([]*graph.GraphHealthScore, error) {
	return m.history, nil
}
func (m *mockGraphRepo) GetSubgraph(ctx context.Context, rootID string, depth int) ([]*graph.Entity, []*graph.Relationship, error) {
	return nil, nil, nil
}

func (m *mockGraphRepo) GetNodePath(ctx context.Context, fromID, toID string) ([]*graph.Entity, []*graph.Relationship, error) {
	return []*graph.Entity{{ID: fromID}, {ID: toID}}, nil, nil
}
func (m *mockGraphRepo) GetTemporalTimeline(ctx context.Context, id string) ([]*graph.Entity, error) {
	return []*graph.Entity{{ID: id}}, nil
}
func (m *mockGraphRepo) GetGraphDiff(ctx context.Context, orgID string, from, to time.Time) (*graph.GraphDiff, error) {
	return &graph.GraphDiff{FromTime: from, ToTime: to}, nil
}
func (m *mockGraphRepo) GetBlastRadius(ctx context.Context, id string) (*graph.BlastRadius, error) {
	return &graph.BlastRadius{NodeID: id, DirectImpactCount: 5}, nil
}
func (m *mockGraphRepo) QuerySemanticGraph(ctx context.Context, query string) (string, error) {
	return "{}", nil
}
func (m *mockGraphRepo) SaveMetricsCache(ctx context.Context, metrics []*graph.NodeMetric) error {
	m.savedMetrics = append(m.savedMetrics, metrics...)
	return nil
}
func (m *mockGraphRepo) GetMetricsCache(ctx context.Context, orgID string) ([]*graph.NodeMetric, error) {
	return m.savedMetrics, nil
}
func (m *mockGraphRepo) SaveHealthScore(ctx context.Context, score *graph.GraphHealthScore) error {
	m.savedScores = append(m.savedScores, score)
	return nil
}
func (m *mockGraphRepo) GetLatestHealthScore(ctx context.Context, orgID string) (*graph.GraphHealthScore, error) {
	if len(m.savedScores) == 0 {
		return nil, nil
	}
	return m.savedScores[len(m.savedScores)-1], nil
}
func (m *mockGraphRepo) RunGraphAlgorithms(ctx context.Context, orgID string) (map[string]*graph.NodeAlgorithmResult, error) {
	return map[string]*graph.NodeAlgorithmResult{
		"n1": {Degree: 2, PageRank: 0.25, Betweenness: 1.0, Community: 1},
	}, nil
}

func TestTwinService_BlastRadius(t *testing.T) {
	repo := &mockGraphRepo{}
	svc := NewTwinService(repo)
	res, err := svc.GetBlastRadius(context.Background(), "n1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.NodeID != "n1" || res.DirectImpactCount != 5 {
		t.Errorf("unexpected blast radius results: %+v", res)
	}
}

func TestTwinService_HealthScore(t *testing.T) {
	repo := &mockGraphRepo{freshness: 0.8}
	svc := NewTwinService(repo)
	orgID := uuid.New()
	score, err := svc.CalculateHealthScore(context.Background(), orgID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if score.OverallScore <= 0.0 {
		t.Errorf("expected dynamic overall score, got %f", score.OverallScore)
	}
	// Sub-metrics must track the real data, not fixed constants: a well
	// connected, grounded, freshly updated org scores its measured dimensions.
	if score.KnowledgeDensity <= 0.0 || score.DocCoverage <= 0.0 || score.Freshness != 0.8 {
		t.Errorf("expected real sub-metrics, got density=%f coverage=%f freshness=%f",
			score.KnowledgeDensity, score.DocCoverage, score.Freshness)
	}
	if len(repo.savedScores) != 1 {
		t.Errorf("expected 1 health score to be saved, got %d", len(repo.savedScores))
	}
}

// TestTwinService_HealthScore_EmptyOrgScoresLow guards against the fabricated
// ~90 the old hardcoded sub-metrics produced for any org. A fresh org with no
// entities, no documents, and no fresh updates must score near 0.
func TestTwinService_HealthScore_EmptyOrgScoresLow(t *testing.T) {
	repo := &mockGraphRepo{
		stats:     &graph.Statistics{}, // 0 entities, 0 documents
		freshness: 0.0,
	}
	svc := NewTwinService(repo)
	orgID := uuid.New()
	score, err := svc.CalculateHealthScore(context.Background(), orgID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if score.OverallScore != 0.0 {
		t.Errorf("empty org must score 0, got overall=%f (density=%f coverage=%f freshness=%f)",
			score.OverallScore, score.KnowledgeDensity, score.DocCoverage, score.Freshness)
	}
	// Explicitly assert it is nowhere near the old fabricated ~90.
	if score.OverallScore >= 50.0 {
		t.Errorf("empty org scored suspiciously high (fabricated?): %f", score.OverallScore)
	}
	if score.DocCoverage != 0.0 || score.KnowledgeDensity != 0.0 {
		t.Errorf("empty org sub-metrics must be 0, got density=%f coverage=%f",
			score.KnowledgeDensity, score.DocCoverage)
	}
}

type stubSource struct {
	val float64
	err error
}

func (s stubSource) OrgDecisionConfidence(ctx context.Context) (float64, error) {
	return s.val, s.err
}
func (s stubSource) OrgComplianceRate(ctx context.Context) (float64, error) {
	return s.val, s.err
}

// TestTwinService_HealthScore_RealSourcesFlow verifies decision_confidence and
// compliance_rate come from the wired sources (and are clamped to [0,1]).
func TestTwinService_HealthScore_RealSourcesFlow(t *testing.T) {
	repo := &mockGraphRepo{freshness: 0.5}
	svc := NewTwinService(repo)
	svc.SetDecisionConfidenceSource(stubSource{val: 0.7})
	svc.SetComplianceSource(stubSource{val: 1.4}) // over 1.0 → must clamp to 1.0

	score, err := svc.CalculateHealthScore(context.Background(), uuid.New())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if score.DecisionConfidence != 0.7 {
		t.Errorf("expected decision_confidence 0.7 from source, got %f", score.DecisionConfidence)
	}
	if score.ComplianceRate != 1.0 {
		t.Errorf("expected compliance_rate clamped to 1.0, got %f", score.ComplianceRate)
	}
}

// TestTwinService_HealthScore_SourceErrorFallsBackToZero ensures a failing
// source degrades to an honest 0 rather than propagating or fabricating.
func TestTwinService_HealthScore_SourceErrorFallsBackToZero(t *testing.T) {
	repo := &mockGraphRepo{freshness: 0.5}
	svc := NewTwinService(repo)
	svc.SetDecisionConfidenceSource(stubSource{val: 0.9, err: errStub})
	svc.SetComplianceSource(stubSource{val: 0.9, err: errStub})

	score, err := svc.CalculateHealthScore(context.Background(), uuid.New())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if score.DecisionConfidence != 0.0 || score.ComplianceRate != 0.0 {
		t.Errorf("expected 0 on source error, got decision=%f compliance=%f",
			score.DecisionConfidence, score.ComplianceRate)
	}
}

func TestTwinService_GetHealthScoreHistory(t *testing.T) {
	repo := &mockGraphRepo{history: []*graph.GraphHealthScore{
		{OverallScore: 40},
		{OverallScore: 55},
		{OverallScore: 73},
	}}
	svc := NewTwinService(repo)
	hist, err := svc.GetHealthScoreHistory(context.Background(), uuid.New(), 30)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(hist) != 3 || hist[0].OverallScore != 40 || hist[2].OverallScore != 73 {
		t.Errorf("expected chronological history, got %+v", hist)
	}
}

func TestTwinService_CacheGDSRun(t *testing.T) {
	repo := &mockGraphRepo{}
	svc := NewTwinService(repo)
	orgID := uuid.New()
	err := svc.CacheGDSRun(context.Background(), orgID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(repo.savedMetrics) != 1 {
		t.Errorf("expected 1 cached GDS metric row, got %d", len(repo.savedMetrics))
	}
}
