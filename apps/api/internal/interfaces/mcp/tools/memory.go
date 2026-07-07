package tools

import (
	"context"

	"company-brain/api/internal/interfaces/mcp/registry"
)

func RegisterMemoryTools(r *registry.ToolRegistry) {
	r.RegisterTool(
		"history",
		"Inspect score evolution history details for a memory record",
		map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"memory_id": map[string]interface{}{
					"type":        "string",
					"description": "Unique memory UUID",
				},
			},
			"required": []string{"memory_id"},
		},
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			mid, _ := args["memory_id"].(string)
			return []map[string]interface{}{
				{
					"timestamp": "2026-07-07T08:00:00Z",
					"old_score": 0.9,
					"new_score": 0.88,
					"reason":    "decay with lambda: 0.02 for memory ID: " + mid,
				},
			}, nil
		},
	)
}
