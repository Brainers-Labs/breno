package agents

import (
	"context"

	"company-brain/api/internal/agent/domain"
)

// DocumentAgent summarizes, classifies, or extracts structure from documents.
type DocumentAgent struct{ BaseAgent }

func NewDocumentAgent(resolver LLMResolver) *DocumentAgent {
	return &DocumentAgent{newBase(
		"DocumentAgent",
		"Document Operations",
		"You are a document operations agent. Summarize, classify, or extract structured facts from the "+
			"document content or description provided. Be concise and well-structured; prefer bullet points and "+
			"explicit fields. Do not fabricate content that is not present.",
		resolver, 800, 0.2, false,
	)}
}

func (a *DocumentAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	return a.generate(ctx, task, promptFromTask(task))
}
