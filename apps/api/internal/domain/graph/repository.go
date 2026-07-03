package graph

import (
	"context"
	"time"
	"company-brain/api/internal/domain/entities"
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
	Search(ctx context.Context, query string, types []string, limit, offset int) ([]*Entity, error)
	GetStatistics(ctx context.Context) (*Statistics, error)
	GetSubgraph(ctx context.Context, rootID string, depth int) ([]*Entity, []*Relationship, error)
}

type ProjectionVersion struct {
	ProjectionID    string    `json:"projection_id"`
	ProcessingRunID string    `json:"processing_run_id"`
	ModelVersion    string    `json:"model_version"`
	PromptVersion   string    `json:"prompt_version"`
	Timestamp       time.Time `json:"timestamp"`
}

type Statistics struct {
	TotalEntities           int64            `json:"total_entities"`
	TotalRelationships      int64            `json:"total_relationships"`
	AverageNodeDegree       float64          `json:"average_node_degree"`
	ConnectedComponents     int64            `json:"connected_components"`
	IsolatedNodes           int64            `json:"isolated_nodes"`
	GraphDensity            float64          `json:"graph_density"`
	LargestEntityType       string           `json:"largest_entity_type"`
	LargestRelationshipType string           `json:"largest_relationship_type"`
	AverageEvidencePerNode  float64          `json:"average_evidence_per_node"`
	ProcessingSuccessRate   float64          `json:"processing_success_rate"`
	DocumentsProcessed      int64            `json:"documents_processed"`
}
