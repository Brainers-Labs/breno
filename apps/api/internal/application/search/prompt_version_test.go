package search

import (
	"strings"
	"testing"
)

// H3.6: the prompt version must be content-addressed, so it is stable for a
// given set of templates and changes when a template changes.

func TestPromptVersion_StableAndNonTrivial(t *testing.T) {
	b := NewPromptBuilder()
	v := b.Version()
	if !strings.HasPrefix(v, "prompt-") || len(v) < 12 {
		t.Fatalf("unexpected prompt version format: %q", v)
	}
	if v != NewPromptBuilder().Version() {
		t.Error("prompt version must be stable across builders for the same templates")
	}
	if v == "v1.0" {
		t.Error("prompt version is still the hardcoded placeholder")
	}
}

func TestComputePromptVersion_ChangesWithContent(t *testing.T) {
	// Same helper, different content, must differ — proving an edit to a
	// prompt template produces a new version id.
	a := hashOf("system A", "cite", "answer", "followup")
	b := hashOf("system B", "cite", "answer", "followup")
	if a == b {
		t.Fatal("changing a template must change the version")
	}
}

// hashOf mirrors computePromptVersion for arbitrary inputs (test-only).
func hashOf(sys, cite, ans, fol string) string {
	orig := []string{systemPromptTemplate, citationPromptTemplate, answerPromptTemplate, followupPromptTemplate}
	systemPromptTemplate, citationPromptTemplate, answerPromptTemplate, followupPromptTemplate = sys, cite, ans, fol
	defer func() {
		systemPromptTemplate, citationPromptTemplate, answerPromptTemplate, followupPromptTemplate = orig[0], orig[1], orig[2], orig[3]
	}()
	return computePromptVersion()
}
