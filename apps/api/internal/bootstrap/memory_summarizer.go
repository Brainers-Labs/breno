package bootstrap

import (
	"context"

	"company-brain/api/internal/ai/providers"
)

// providerSummarizer adapts the AI provider to the memory engine's
// Summarizer port (P3.4 compression of expiring working memories).
type providerSummarizer struct {
	provider providers.ModelProvider
}

func (s *providerSummarizer) Summarize(ctx context.Context, text string, maxTokens int) (string, error) {
	resp, err := s.provider.Generate(ctx, providers.GenerateRequest{
		SystemPrompt: "You condense expiring organizational working memories into a durable digest. Keep every distinct fact, decision, and question topic; drop pleasantries and duplication. Output plain prose, no preamble.",
		UserPrompt:   "Condense these interaction records into a compact digest:\n\n" + text,
		MaxTokens:    maxTokens,
		Temperature:  0.1,
	})
	if err != nil {
		return "", err
	}
	return resp.Content, nil
}
