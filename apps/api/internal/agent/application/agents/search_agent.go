package agents

import (
	"context"
	"strings"

	"company-brain/api/internal/agent/domain"
)

// SearchAgent does real RAG: it retrieves org-scoped evidence (documents +
// graph entities) via its retrievers, then asks the LLM to answer grounded in
// that evidence only. Provider is resolved per-org.
type SearchAgent struct {
	BaseAgent
	retrievers []Retriever
}

func NewSearchAgent(resolver LLMResolver, retrievers ...Retriever) *SearchAgent {
	return &SearchAgent{
		BaseAgent: newBase(
			"SearchAgent",
			"Retriever and Knowledge Synthesizer",
			"You are a retrieval-augmented answering agent for an organization's internal knowledge base. "+
				"Answer strictly from the EVIDENCE provided. Do not invent names, numbers, or dates. If the evidence "+
				"is insufficient, say so plainly.",
			resolver, 700, 0.2, false,
		),
		retrievers: retrievers,
	}
}

func (a *SearchAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	var evidence strings.Builder
	for _, r := range a.retrievers {
		if s, err := r.Gather(ctx, task.OrgID, task.Goal, 6); err == nil && strings.TrimSpace(s) != "" {
			evidence.WriteString(strings.ToUpper(r.Name()) + ":\n" + s + "\n")
		}
	}

	var prompt string
	if evidence.Len() == 0 {
		prompt = "No organizational evidence was found for this question.\n\nGOAL: " + task.Goal +
			"\n\nState clearly that there is no grounded evidence to answer, rather than inventing one."
	} else {
		prompt = "Answer the GOAL using ONLY the EVIDENCE below. Cite specifics from it; if it is insufficient, say so.\n\n" +
			"EVIDENCE:\n" + evidence.String() + "\nGOAL: " + task.Goal
	}
	return a.generate(ctx, task, prompt)
}
