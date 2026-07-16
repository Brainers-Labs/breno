package prompts_test

import (
	"strings"
	"testing"

	"company-brain/api/internal/ai/prompts"
)

func TestParseDepth(t *testing.T) {
	tests := []struct {
		in   string
		want prompts.Depth
	}{
		{"concise", prompts.DepthConcise},
		{"detailed", prompts.DepthDetailed},
		{"full-notes", prompts.DepthFullNotes},
		{"", prompts.DepthDetailed},
		{"nonsense", prompts.DepthDetailed},
	}
	for _, tc := range tests {
		if got := prompts.ParseDepth(tc.in); got != tc.want {
			t.Errorf("ParseDepth(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// The depth selector must actually change the instruction the model receives —
// it was previously accepted, stored, and ignored.
func TestBuildChunkPromptAtDepthChangesTheSummaryInstruction(t *testing.T) {
	concise := prompts.BuildChunkPromptAtDepth("c0", "Doc", "text", prompts.DepthConcise).User
	detailed := prompts.BuildChunkPromptAtDepth("c0", "Doc", "text", prompts.DepthDetailed).User
	full := prompts.BuildChunkPromptAtDepth("c0", "Doc", "text", prompts.DepthFullNotes).User

	if concise == detailed || detailed == full || concise == full {
		t.Fatal("each depth must produce a distinct prompt")
	}
	if !strings.Contains(concise, "One or two sentences") {
		t.Errorf("concise prompt lacks its instruction: %s", concise)
	}
	if !strings.Contains(full, "bullet points") {
		t.Errorf("full-notes prompt lacks its instruction: %s", full)
	}
}

// Depth changes only the summary; extraction must not vary with it, or the
// graph would thin out just because the reader wanted a shorter write-up.
func TestDepthDoesNotChangeExtractionSchema(t *testing.T) {
	for _, d := range []prompts.Depth{prompts.DepthConcise, prompts.DepthDetailed, prompts.DepthFullNotes} {
		p := prompts.BuildChunkPromptAtDepth("c0", "Doc", "text", d)
		for _, want := range []string{`"entities"`, `"relationships"`, `"temp_id"`, `"source_text"`} {
			if !strings.Contains(p.User, want) {
				t.Errorf("depth %q dropped %s from the schema", d, want)
			}
		}
	}
}

// The default builder must stay equivalent to detailed, so uploads are
// unaffected by the capture selector.
func TestBuildChunkPromptDefaultsToDetailed(t *testing.T) {
	got := prompts.BuildChunkPrompt("c0", "Doc", "text").User
	want := prompts.BuildChunkPromptAtDepth("c0", "Doc", "text", prompts.DepthDetailed).User
	if got != want {
		t.Error("BuildChunkPrompt must match the detailed depth")
	}
}
