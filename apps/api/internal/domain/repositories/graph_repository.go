package repositories

import (
	"context"
)

type KnowledgeGraphRepository interface {
	CreateNode(ctx context.Context, label string, properties map[string]interface{}) (string, error)
	CreateRelationship(ctx context.Context, fromID, toID, relType string, properties map[string]interface{}) error
	DeleteNode(ctx context.Context, id string) error
	Query(ctx context.Context, cypher string, params map[string]interface{}) ([]map[string]interface{}, error)
}
