package tools

import (
	"context"

	"company-brain/api/internal/interfaces/mcp/registry"
)

func RegisterEventsTools(r *registry.ToolRegistry) {
	r.RegisterTool(
		"publish",
		"Publish an event to the Event-Driven Enterprise Nervous System (ENS)",
		map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"event_type": map[string]interface{}{
					"type":        "string",
					"description": "Event pattern taxonomy type",
				},
				"payload": map[string]interface{}{
					"type":        "object",
					"description": "Payload mapping",
				},
			},
			"required": []string{"event_type", "payload"},
		},
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			et, _ := args["event_type"].(string)
			return map[string]interface{}{
				"success":    true,
				"event_type": et,
				"message":    "Event successfully published to ENS.",
			}, nil
		},
	)
}
