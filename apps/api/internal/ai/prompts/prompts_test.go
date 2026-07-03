package prompts_test

import (
	"strings"
	"testing"

	"company-brain/api/internal/ai/prompts"
)

func TestBuildChunkPrompt_ContainsChunkID(t *testing.T) {
	p := prompts.BuildChunkPrompt("chunk_3", "Q3 Strategy Document", "Alice leads the team.")
	if !strings.Contains(p.User, "chunk_3") {
		t.Error("expected user prompt to contain chunk ID")
	}
}

func TestBuildChunkPrompt_ContainsDocTitle(t *testing.T) {
	p := prompts.BuildChunkPrompt("chunk_0", "Annual Report 2024", "Revenues increased.")
	if !strings.Contains(p.User, "Annual Report 2024") {
		t.Error("expected user prompt to contain document title")
	}
}

func TestBuildChunkPrompt_ContainsChunkText(t *testing.T) {
	text := "Sarah Chen leads the Data Platform team and reports to Michael Torres."
	p := prompts.BuildChunkPrompt("chunk_0", "Team Structure", text)
	if !strings.Contains(p.User, text) {
		t.Error("expected user prompt to contain chunk text")
	}
}

func TestBuildChunkPrompt_SystemPromptNotEmpty(t *testing.T) {
	p := prompts.BuildChunkPrompt("chunk_0", "Doc", "Some text.")
	if strings.TrimSpace(p.System) == "" {
		t.Error("system prompt must not be empty")
	}
}

func TestBuildChunkPrompt_HasVersion(t *testing.T) {
	p := prompts.BuildChunkPrompt("chunk_0", "Doc", "Some text.")
	if p.Version == "" {
		t.Error("prompt must have a version string")
	}
}

func TestBuildChunkPrompt_SystemContainsFewShotExample(t *testing.T) {
	p := prompts.BuildChunkPrompt("chunk_0", "Doc", "Some text.")
	if !strings.Contains(p.System, "EXAMPLE") {
		t.Error("system prompt must contain few-shot examples")
	}
}

func TestPromptVersion(t *testing.T) {
	if prompts.Version == "" {
		t.Error("prompt version must not be empty")
	}
}
