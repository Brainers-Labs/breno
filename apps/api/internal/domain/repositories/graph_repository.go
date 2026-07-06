package repositories

import (
	"company-brain/api/internal/domain/entities"
	"context"
)

type KnowledgeGraphRepository interface {
	// Low-level graph primitives
	CreateNode(ctx context.Context, label string, properties map[string]interface{}) (string, error)
	CreateRelationship(ctx context.Context, fromID, toID, relType string, properties map[string]interface{}) error
	DeleteNode(ctx context.Context, id string) error
	Query(ctx context.Context, cypher string, params map[string]interface{}) ([]map[string]interface{}, error)

	// High-level typed sync methods for AI pipeline
	CreateDocumentNode(ctx context.Context, doc *entities.Document) error
	CreateEntityNode(ctx context.Context, entity *entities.AIEntity) error
	CreateRelationshipFromExtraction(ctx context.Context, rel *entities.AIRelationship) error
}
