package tools

import (
	"context"

	"company-brain/api/internal/interfaces/mcp/registry"
)

func RegisterSearchTools(r *registry.ToolRegistry) {
	r.RegisterTool(
		"query_knowledge",
		"Ask a natural language question against the organizational knowledge base",
		map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"question": map[string]interface{}{
					"type":        "string",
					"description": "The user query or question",
				},
			},
			"required": []string{"question"},
		},
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			q, _ := args["question"].(string)
			return map[string]interface{}{
				"answer":          "Simulated knowledge retrieval for: " + q,
				"grounding_score": 0.88,
				"citations":       []string{"policy.pdf"},
			}, nil
		},
	)

	r.RegisterTool(
		"search",
		"Perform keyword and semantic search over ingested assets",
		map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"query": map[string]interface{}{
					"type":        "string",
					"description": "Keywords or query string",
				},
			},
			"required": []string{"query"},
		},
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			q, _ := args["query"].(string)
			return []map[string]interface{}{
				{
					"title":   "Ingested Memo",
					"snippet": "Contains semantic matching results for: " + q,
					"score":   0.95,
				},
			}, nil
		},
	)
}
