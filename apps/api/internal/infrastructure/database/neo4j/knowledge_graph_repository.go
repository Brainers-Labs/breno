package neo4j

import (
	"context"
	"fmt"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/infrastructure/database/neo4j/cypher"
	"github.com/neo4j/neo4j-go-driver/v5/neo4j"
)

type KnowledgeGraphRepositoryImpl struct {
	client *Client
}

func NewKnowledgeGraphRepository(client *Client) repositories.KnowledgeGraphRepository {
	return &KnowledgeGraphRepositoryImpl{client: client}
}

// ── Low-level primitives ──────────────────────────────────────────────────────

func (r *KnowledgeGraphRepositoryImpl) CreateNode(ctx context.Context, label string, properties map[string]interface{}) (string, error) {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeWrite})
	defer session.Close(ctx)

	query := fmt.Sprintf(cypher.CreateNode, label)
	result, err := session.ExecuteWrite(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		res, err := tx.Run(ctx, query, map[string]interface{}{"props": properties})
		if err != nil {
			return nil, err
		}
		if res.Next(ctx) {
			record := res.Record()
			id, _ := record.Get("id")
			return id, nil
		}
		return "", fmt.Errorf("no node ID returned by Cypher query")
	})
	if err != nil {
		return "", fmt.Errorf("failed to create neo4j graph node: %w", err)
	}
	return result.(string), nil
}

func (r *KnowledgeGraphRepositoryImpl) CreateRelationship(ctx context.Context, fromID, toID, relType string, properties map[string]interface{}) error {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeWrite})
	defer session.Close(ctx)

	query := fmt.Sprintf(cypher.CreateRelationship, relType)
	_, err := session.ExecuteWrite(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		return tx.Run(ctx, query, map[string]interface{}{"fromID": fromID, "toID": toID, "props": properties})
	})
	if err != nil {
		return fmt.Errorf("failed to establish neo4j relationship link: %w", err)
	}
	return nil
}

func (r *KnowledgeGraphRepositoryImpl) DeleteNode(ctx context.Context, id string) error {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeWrite})
	defer session.Close(ctx)

	_, err := session.ExecuteWrite(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		return tx.Run(ctx, cypher.DeleteNode, map[string]interface{}{"id": id})
	})
	if err != nil {
		return fmt.Errorf("failed to detach delete neo4j node: %w", err)
	}
	return nil
}

func (r *KnowledgeGraphRepositoryImpl) Query(ctx context.Context, cypherQuery string, params map[string]interface{}) ([]map[string]interface{}, error) {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	res, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		result, err := tx.Run(ctx, cypherQuery, params)
		if err != nil {
			return nil, err
		}
		var records []map[string]interface{}
		for result.Next(ctx) {
			records = append(records, result.Record().AsMap())
		}
		return records, nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to execute read query: %w", err)
	}
	return res.([]map[string]interface{}), nil
}

// ── High-level AI sync methods ────────────────────────────────────────────────

// CreateDocumentNode creates a :Document node in the graph.
func (r *KnowledgeGraphRepositoryImpl) CreateDocumentNode(ctx context.Context, doc *entities.Document) error {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeWrite})
	defer session.Close(ctx)

	_, err := session.ExecuteWrite(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		return tx.Run(ctx, `
			MERGE (d:Document {id: $id})
			ON CREATE SET d.title = $title, d.org_id = $org_id, d.status = $status, d.created_at = $created_at
			ON MATCH  SET d.status = $status
		`, map[string]interface{}{
			"id":         doc.ID,
			"title":      doc.Title,
			"org_id":     doc.OrgID,
			"status":     doc.Status,
			"created_at": doc.CreatedAt.String(),
		})
	})
	if err != nil {
		return fmt.Errorf("neo4j: failed to upsert document node: %w", err)
	}
	return nil
}

// CreateEntityNode creates a typed entity node and links it to its source document.
func (r *KnowledgeGraphRepositoryImpl) CreateEntityNode(ctx context.Context, entity *entities.AIEntity) error {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeWrite})
	defer session.Close(ctx)

	_, err := session.ExecuteWrite(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		// MERGE on (id) so reprocessing doesn't duplicate nodes
		return tx.Run(ctx, fmt.Sprintf(`
			MERGE (e:%s {id: $id})
			ON CREATE SET
				e.name = $name,
				e.description = $description,
				e.confidence = $confidence,
				e.doc_id = $doc_id,
				e.chunk_id = $chunk_id,
				e.source_text = $source_text,
				e.created_at = $created_at
			WITH e
			MATCH (d:Document {id: $doc_id})
			MERGE (d)-[:CONTAINS]->(e)
		`, entity.EntityType), map[string]interface{}{
			"id":          entity.ID,
			"name":        entity.Name,
			"description": entity.Description,
			"confidence":  entity.ConfidenceScore,
			"doc_id":      entity.DocID,
			"chunk_id":    entity.ChunkID,
			"source_text": entity.SourceText,
			"created_at":  entity.CreatedAt.String(),
		})
	})
	if err != nil {
		return fmt.Errorf("neo4j: failed to upsert entity node: %w", err)
	}
	return nil
}

// CreateRelationshipFromExtraction creates a typed relationship between two entity nodes.
func (r *KnowledgeGraphRepositoryImpl) CreateRelationshipFromExtraction(ctx context.Context, rel *entities.AIRelationship) error {
	session := r.client.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeWrite})
	defer session.Close(ctx)

	_, err := session.ExecuteWrite(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		return tx.Run(ctx, fmt.Sprintf(`
			MATCH (from {id: $from_id})
			MATCH (to {id: $to_id})
			MERGE (from)-[r:%s {id: $id}]->(to)
			ON CREATE SET
				r.confidence = $confidence,
				r.source_text = $source_text,
				r.chunk_id = $chunk_id,
				r.doc_id = $doc_id,
				r.created_at = $created_at
		`, rel.RelationType), map[string]interface{}{
			"id":          rel.ID,
			"from_id":     rel.FromEntityID,
			"to_id":       rel.ToEntityID,
			"confidence":  rel.ConfidenceScore,
			"source_text": rel.SourceText,
			"chunk_id":    rel.ChunkID,
			"doc_id":      rel.DocID,
			"created_at":  rel.CreatedAt.String(),
		})
	})
	if err != nil {
		return fmt.Errorf("neo4j: failed to create extraction relationship: %w", err)
	}
	return nil
}
