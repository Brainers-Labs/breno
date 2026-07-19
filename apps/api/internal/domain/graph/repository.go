package graph

import (
	"company-brain/api/internal/domain/entities"
	"context"
	"time"
)

type Repository interface {
	SyncDocument(ctx context.Context, doc *entities.Document) error
	SyncEntities(ctx context.Context, version *ProjectionVersion, entities []*entities.AIEntity) error
	SyncRelationships(ctx context.Context, version *ProjectionVersion, rels []*entities.AIRelationship) error

	GetNodes(ctx context.Context, filters map[string]interface{}, limit, offset int) ([]*Entity, error)
	GetEdges(ctx context.Context, limit, offset int) ([]*Relationship, error)
	GetNodeByID(ctx context.Context, id string) (*Entity, error)
	GetNodeRelationships(ctx context.Context, id string) ([]*Relationship, error)
	GetNodeEvidence(ctx context.Context, id string) ([]*Evidence, error)
	// GetDocumentEntities returns the entities extracted from one document —
	// the reverse traversal of GetNodeEvidence (entity -> its documents).
	// Powers the personal edition's per-card Connections/Graph tabs, which are
	// rooted on a document rather than an entity.
	GetDocumentEntities(ctx context.Context, docID string) ([]*Entity, error)
	Search(ctx context.Context, query string, types []string, limit, offset int) ([]*Entity, error)
	GetStatistics(ctx context.Context) (*Statistics, error)
	// GetKnowledgeFreshness returns the fraction (0..1) of the org's entities
	// updated within the freshness window, computed from entity updated_at
	// timestamps. Empty orgs return 0. Used by the graph health score so
	// freshness reflects real recency rather than a hardcoded constant.
	GetKnowledgeFreshness(ctx context.Context) (float64, error)
	// GetEntityTypeDistribution returns the org's entity counts grouped by
	// type, highest first. Powers the dashboard's entity-distribution chart.
	GetEntityTypeDistribution(ctx context.Context) ([]EntityTypeCount, error)
	GetSubgraph(ctx context.Context, rootID string, depth int) ([]*Entity, []*Relationship, error)

	// G7 Organizational Digital Twin
	GetNodePath(ctx context.Context, fromID, toID string) ([]*Entity, []*Relationship, error)
	GetTemporalTimeline(ctx context.Context, id string) ([]*Entity, error)
	GetGraphDiff(ctx context.Context, orgID string, from, to time.Time) (*GraphDiff, error)
	GetBlastRadius(ctx context.Context, id string) (*BlastRadius, error)
	QuerySemanticGraph(ctx context.Context, query string) (string, error)

	// Metrics & Health Caching
	SaveMetricsCache(ctx context.Context, metrics []*NodeMetric) error
	GetMetricsCache(ctx context.Context, orgID string) ([]*NodeMetric, error)
	SaveHealthScore(ctx context.Context, score *GraphHealthScore) error
	GetLatestHealthScore(ctx context.Context, orgID string) (*GraphHealthScore, error)
	// GetHealthScoreHistory returns the org's most recent health scores in
	// chronological (oldest-first) order, capped at limit. Powers the
	// dashboard's knowledge-health trend chart.
	GetHealthScoreHistory(ctx context.Context, orgID string, limit int) ([]*GraphHealthScore, error)

	// Graph algorithms (degree, PageRank, betweenness, communities) computed
	// in Go over the exported org-scoped entity graph — see
	// infrastructure/graph/algorithms.go for the implementations.
	RunGraphAlgorithms(ctx context.Context, orgID string) (map[string]*NodeAlgorithmResult, error)
}

type ProjectionVersion struct {
	ProjectionID    string    `json:"projection_id"`
	ProcessingRunID string    `json:"processing_run_id"`
	ModelVersion    string    `json:"model_version"`
	PromptVersion   string    `json:"prompt_version"`
	Timestamp       time.Time `json:"timestamp"`
}

// EntityTypeCount is the number of entities of a given type within an org.
type EntityTypeCount struct {
	Type  string `json:"type"`
	Count int64  `json:"count"`
}

type Statistics struct {
	TotalEntities           int64   `json:"total_entities"`
	TotalRelationships      int64   `json:"total_relationships"`
	AverageNodeDegree       float64 `json:"average_node_degree"`
	ConnectedComponents     int64   `json:"connected_components"`
	IsolatedNodes           int64   `json:"isolated_nodes"`
	GraphDensity            float64 `json:"graph_density"`
	LargestEntityType       string  `json:"largest_entity_type"`
	LargestRelationshipType string  `json:"largest_relationship_type"`
	AverageEvidencePerNode  float64 `json:"average_evidence_per_node"`
	ProcessingSuccessRate   float64 `json:"processing_success_rate"`
	DocumentsProcessed      int64   `json:"documents_processed"`
}
