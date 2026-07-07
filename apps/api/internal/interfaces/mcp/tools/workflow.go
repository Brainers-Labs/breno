package tools

import (
	"context"

	"company-brain/api/internal/interfaces/mcp/registry"
)

func RegisterWorkflowTools(r *registry.ToolRegistry) {
	r.RegisterTool(
		"workflow_list",
		"List all executed workflows and task runs",
		nil,
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			return []map[string]interface{}{
				{
					"name":   "GDPR Assessment Workflow",
					"status": "completed",
					"steps":  5,
				},
			}, nil
		},
	)
}
