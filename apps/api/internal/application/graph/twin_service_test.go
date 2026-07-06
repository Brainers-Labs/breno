package graph

import (
	"context"
	"testing"
	"time"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/graph"
	"github.com/google/uuid"
)

type mockGraphRepo struct {
	savedScores  []*graph.GraphHealthScore
	savedMetrics []*graph.NodeMetric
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
func (m *mockGraphRepo) Search(ctx context.Context, query string, types []string, limit, offset int) ([]*graph.Entity, error) {
	return nil, nil
}
func (m *mockGraphRepo) GetStatistics(ctx context.Context) (*graph.Statistics, error) {
	return &graph.Statistics{
		TotalEntities:      10,
		TotalRelationships: 20,
		AverageNodeDegree:  4.0,
	}, nil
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
func (m *mockGraphRepo) RunGDSCentrality(ctx context.Context) (map[string]float64, error) {
	return map[string]float64{"n1": 2.5}, nil
}
func (m *mockGraphRepo) RunGDSLouvain(ctx context.Context) (map[string]int64, error) {
	return map[string]int64{"n1": 1}, nil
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
	repo := &mockGraphRepo{}
	svc := NewTwinService(repo)
	orgID := uuid.New()
	score, err := svc.CalculateHealthScore(context.Background(), orgID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if score.OverallScore <= 0.0 {
		t.Errorf("expected dynamic overall score, got %f", score.OverallScore)
	}
	if len(repo.savedScores) != 1 {
		t.Errorf("expected 1 health score to be saved, got %d", len(repo.savedScores))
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
