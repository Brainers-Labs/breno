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

	// CreateDocumentLink adds a user-curated (:Document)-[:LINKED_TO]->(:Document)
	// edge between two existing Document nodes, matched by their id property —
	// as opposed to CreateRelationship, which matches by Neo4j's internal
	// elementId and expects the caller to already hold that from a prior
	// CreateNode call. Symmetric: the Knowledge Map graph view should show a
	// manual link the same way regardless of which side it reads from.
	CreateDocumentLink(ctx context.Context, docIDA, docIDB string) error
	// DeleteDocumentLink removes a LINKED_TO edge in either direction.
	DeleteDocumentLink(ctx context.Context, docIDA, docIDB string) error
	// LinkedDocuments returns the ids of documents manually linked to docID.
	LinkedDocuments(ctx context.Context, docID string) ([]string, error)
}
