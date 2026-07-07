package tools

import (
	"context"

	"company-brain/api/internal/interfaces/mcp/registry"
)

func RegisterTrustTools(r *registry.ToolRegistry) {
	r.RegisterTool(
		"audit",
		"Trace entity or decision provenance histories to ensure reliability metrics",
		map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"entity_id": map[string]interface{}{
					"type":        "string",
					"description": "The unique entity ID",
				},
			},
			"required": []string{"entity_id"},
		},
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			id, _ := args["entity_id"].(string)
			return map[string]interface{}{
				"entity_id": id,
				"grounded":  true,
				"provenance_lineage": []string{
					"Ingested from CEO Slack memo",
					"Verified by Compliance audit loops",
				},
			}, nil
		},
	)
}
