package agents

import (
	"context"

	"company-brain/api/internal/agent/domain"
)

// SearchAgent answers knowledge questions. LLM-backed with per-org routing; a
// grounded-retrieval tool is wired in a follow-up so it can cite documents.
type SearchAgent struct{ BaseAgent }

func NewSearchAgent(resolver LLMResolver) *SearchAgent {
	return &SearchAgent{newBase(
		"SearchAgent",
		"Retriever and Knowledge Synthesizer",
		"You are a knowledge retrieval and synthesis agent for an organization's internal knowledge base. "+
			"Answer the goal concisely and factually. If you lack grounded evidence for a specific claim, say so "+
			"explicitly rather than inventing names, numbers, or dates.",
		resolver, 700, 0.3, false,
	)}
}

func (a *SearchAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	return a.generate(ctx, task, promptFromTask(task))
}
