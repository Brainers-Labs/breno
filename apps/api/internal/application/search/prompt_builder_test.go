package search

import (
	"strings"
	"testing"
)

func TestPromptBuilder_BuildSystemPrompt(t *testing.T) {
	builder := NewPromptBuilder()
	prompt := builder.BuildSystemPrompt()

	if !strings.Contains(prompt, "Arvix") {
		t.Errorf("expected system prompt to contain 'Arvix', got: %s", prompt)
	}
	if !strings.Contains(prompt, "Chunk ID") {
		t.Errorf("expected system prompt to contain citation rules, got: %s", prompt)
	}
}

func TestPromptBuilder_BuildAnswerPrompt(t *testing.T) {
	builder := NewPromptBuilder()
	prompt := builder.BuildAnswerPrompt("What is the policy?", "Context content")

	if !strings.Contains(prompt, "What is the policy?") {
		t.Errorf("expected prompt to contain question, got: %s", prompt)
	}
	if !strings.Contains(prompt, "Context content") {
		t.Errorf("expected prompt to contain context, got: %s", prompt)
	}
}
