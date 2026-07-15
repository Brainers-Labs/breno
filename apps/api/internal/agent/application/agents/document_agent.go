package agents

import (
	"context"
	"strings"

	"company-brain/api/internal/agent/domain"
)

// DocumentAgent summarizes/classifies the org's documents. It lists real
// documents via its retriever, then reasons over them with the LLM.
type DocumentAgent struct {
	BaseAgent
	docs Retriever
}

func NewDocumentAgent(resolver LLMResolver, docs Retriever) *DocumentAgent {
	return &DocumentAgent{
		BaseAgent: newBase(
			"DocumentAgent",
			"Document Operations",
			"You are a document operations agent. Given the organization's documents and the goal, summarize, "+
				"classify, or extract structure. Be concise and structured; do not fabricate documents that are not listed.",
			resolver, 800, 0.2, false,
		),
		docs: docs,
	}
}

func (a *DocumentAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	prompt := promptFromTask(task)
	if a.docs != nil {
		if list, err := a.docs.Gather(ctx, task.OrgID, task.Goal, 25); err == nil && strings.TrimSpace(list) != "" {
			prompt = "DOCUMENTS IN THIS ORGANIZATION:\n" + list + "\n" + prompt
		}
	}
	return a.generate(ctx, task, prompt)
}
