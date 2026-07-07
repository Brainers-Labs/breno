package resources

import (
	"context"

	"company-brain/api/internal/interfaces/mcp/registry"
)

func RegisterResources(r *registry.ToolRegistry) {
	r.RegisterResource(
		"organization://graph",
		"Knowledge Graph Summary",
		"Browse structural metrics and communities representing the twin graph state",
		"text/plain",
		func(ctx context.Context, uri string) (string, error) {
			return "Knowledge Graph Summary:\nNodes: 1250\nRelationships: 3480\nDensity: 0.22", nil
		},
	)

	r.RegisterResource(
		"organization://memory",
		"Organizational Memory Catalog",
		"Browse validated and preferred organizational memory entries",
		"text/plain",
		func(ctx context.Context, uri string) (string, error) {
			return "Organizational Memory Catalog:\nPreferred: 45\nValidated: 112\nObserved: 340", nil
		},
	)
}
