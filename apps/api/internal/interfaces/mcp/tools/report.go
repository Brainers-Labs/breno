package tools

import (
	"context"

	"company-brain/api/internal/interfaces/mcp/registry"
)

func RegisterReportTools(r *registry.ToolRegistry) {
	r.RegisterTool(
		"generate_report",
		"Generate intelligence report summaries: executive digests, risk indices, and daily logs",
		map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"report_type": map[string]interface{}{
					"type":        "string",
					"description": "daily|weekly|executive|risk",
				},
			},
			"required": []string{"report_type"},
		},
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			rt, _ := args["report_type"].(string)
			return map[string]interface{}{
				"report_type": rt,
				"summary":     "Synthesis generated report on knowledge health index.",
				"sections": []string{
					"Key Findings: God nodes degree count reduction of 5%",
					"New Community Formations: 3 discovered in Engineering",
				},
			}, nil
		},
	)
}
