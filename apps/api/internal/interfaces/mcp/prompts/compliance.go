package prompts

import (
	"context"
	"fmt"

	"company-brain/api/internal/interfaces/mcp/registry"
)

func RegisterPrompts(r *registry.ToolRegistry) {
	r.RegisterPrompt(
		"Review Compliance",
		"Review a document or change against the compliance policies",
		[]registry.PromptArgument{
			{
				Name:        "document",
				Description: "Content or name of the document to inspect",
				Required:    true,
			},
		},
		func(ctx context.Context, args map[string]string) (string, error) {
			doc := args["document"]
			return fmt.Sprintf("You are a Compliance Officer. Please audit the following document: '%s' against GDPR, HIPAA, and security policies.", doc), nil
		},
	)

	r.RegisterPrompt(
		"Generate Executive Report",
		"Generate an executive intelligence summary report prompt template",
		nil,
		func(ctx context.Context, args map[string]string) (string, error) {
			return "You are an Executive Analyst. Please synthesize a high-level digital twin graph health report emphasizing potential organizational bottlenecks.", nil
		},
	)
}
