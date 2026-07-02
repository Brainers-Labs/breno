package neo4j

import (
	"context"
	"fmt"

	"github.com/neo4j/neo4j-go-driver/v5/neo4j"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/infrastructure/database/neo4j/cypher"
)

type KnowledgeGraphRepositoryImpl struct {
	client *Client
}

func NewKnowledgeGraphRepository(client *Client) repositories.KnowledgeGraphRepository {
	return &KnowledgeGraphRepositoryImpl{client: client}
}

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
		return tx.Run(ctx, query, map[string]interface{}{
			"fromID": fromID,
			"toID":   toID,
			"props":  properties,
		})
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
			record := result.Record()
			records = append(records, record.AsMap())
		}
		return records, nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to execute read query: %w", err)
	}

	return res.([]map[string]interface{}), nil
}
