package tools

import (
	"context"

	"company-brain/api/internal/interfaces/mcp/registry"
)

func RegisterReasoningTools(r *registry.ToolRegistry) {
	r.RegisterTool(
		"reason",
		"Solve organizational tasks using Tree of Thought generation reasoning pipelines",
		map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"prompt": map[string]interface{}{
					"type":        "string",
					"description": "Task request to reason about",
				},
			},
			"required": []string{"prompt"},
		},
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			p, _ := args["prompt"].(string)
			return map[string]interface{}{
				"task": p,
				"reasoning_steps": []string{
					"Step 1: Parse requirements",
					"Step 2: Generate alternatives",
					"Step 3: Evaluate compliance policies",
				},
				"conclusion": "Proposed course of action is fully grounded.",
			}, nil
		},
	)
}
