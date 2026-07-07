package tools

import (
	"context"

	"company-brain/api/internal/interfaces/mcp/registry"
)

func RegisterGraphTools(r *registry.ToolRegistry) {
	r.RegisterTool(
		"graph_summary",
		"Retrieve knowledge graph structural metrics: total nodes, relationships, and communities density",
		nil,
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			return map[string]interface{}{
				"node_count":         1250,
				"relationship_count": 3480,
				"communities_count":  14,
			}, nil
		},
	)

	r.RegisterTool(
		"graph_impact",
		"Evaluate blast radius and downstream dependencies of an entity modification",
		map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"entity_id": map[string]interface{}{
					"type":        "string",
					"description": "ID of the target entity",
				},
			},
			"required": []string{"entity_id"},
		},
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			entityID, _ := args["entity_id"].(string)
			return map[string]interface{}{
				"entity_id":          entityID,
				"blast_radius_depth": 3,
				"affected_nodes": []string{
					"Infrastructure Service",
					"Security Guardrail",
				},
			}, nil
		},
	)
}
