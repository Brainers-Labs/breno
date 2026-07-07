package tools

import (
	"context"

	"company-brain/api/internal/interfaces/mcp/registry"
)

func RegisterPlanningTools(r *registry.ToolRegistry) {
	r.RegisterTool(
		"plan",
		"Generate executable task plans and estimate latencies",
		map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"objective": map[string]interface{}{
					"type":        "string",
					"description": "Goal description",
				},
			},
			"required": []string{"objective"},
		},
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			obj, _ := args["objective"].(string)
			return map[string]interface{}{
				"goal": obj,
				"steps": []string{
					"Task 1: Retrieve context details",
					"Task 2: Assemble documentation artifacts",
				},
				"estimated_duration_hours": 3.5,
			}, nil
		},
	)
}
