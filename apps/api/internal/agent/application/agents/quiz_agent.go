package agents

import (
	"context"
	"strings"

	"company-brain/api/internal/agent/domain"
)

// QuizAgent generates a multiple-choice quiz strictly from the org's saved
// knowledge — the Agent Runtime counterpart to the Review/spaced-repetition
// feature, for "quiz me on X right now" rather than the scheduled review
// queue. It reuses the same evidence-gathering Retrievers as SearchAgent
// (knowledge_search, graph_search) rather than a new data path: a quiz
// question is exactly as evidence-gated as an answer is, so the existing
// retrieve-then-generate shape fits without inventing a new one. It does not
// persist into the quiz_questions/spaced-repetition tables that back /review
// — this is a lightweight, ad hoc complement, not a re-implementation of
// that scheduling system.
type QuizAgent struct {
	BaseAgent
	retrievers []Retriever
}

func NewQuizAgent(resolver LLMResolver, retrievers ...Retriever) *QuizAgent {
	return &QuizAgent{
		BaseAgent: newBase(
			"QuizAgent",
			"Quiz Writer",
			"You write a multiple-choice quiz STRICTLY from the EVIDENCE provided. Never invent facts, names, or "+
				"numbers not present in the evidence — every question and its correct answer must be directly supported "+
				"by it. Respond with ONLY JSON: "+
				`{"questions": [{"question": string, "options": [string, string, string, string], "correct_index": int, "difficulty": "easy"|"medium"|"hard"}]}. `+
				"Write 5 questions unless the goal asks for a different number. If the evidence is too thin to support "+
				"that many good questions, write fewer rather than padding with trivial or repetitive ones.",
			resolver, 900, 0.3, true,
		),
		retrievers: retrievers,
	}
}

func (a *QuizAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	var evidence strings.Builder
	for _, r := range a.retrievers {
		if s, err := r.Gather(ctx, task.OrgID, task.Goal, 8); err == nil && strings.TrimSpace(s) != "" {
			evidence.WriteString(strings.ToUpper(r.Name()) + ":\n" + s + "\n")
		}
	}

	var prompt string
	if evidence.Len() == 0 {
		prompt = "No saved knowledge was found matching this goal.\n\nGOAL: " + task.Goal +
			`\n\nRespond with {"questions": []} rather than inventing quiz questions with no grounding.`
	} else {
		prompt = "Write the quiz described in GOAL using ONLY the EVIDENCE below.\n\n" +
			"EVIDENCE:\n" + evidence.String() + "\nGOAL: " + task.Goal
	}
	return a.generate(ctx, task, prompt)
}
