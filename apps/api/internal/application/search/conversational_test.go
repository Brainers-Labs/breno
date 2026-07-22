package search

import "testing"

// TestIsConversational_GreetingAddressedByName covers a reported bug: "Hello
// Arvix" fell through to the canned evidence-first refusal because the
// greeting regex only matched a bare greeting with nothing else, and
// "arvix" broke the end-of-string anchor.
func TestIsConversational_GreetingAddressedByName(t *testing.T) {
	cases := []string{
		"Hello arvix",
		"hello, arvix!",
		"Hey Arvix",
		"hi there",
		"hi",
		"Hey!",
	}
	for _, q := range cases {
		if !isConversational(q) {
			t.Errorf("isConversational(%q) = false, want true", q)
		}
	}
}

func TestIsConversational_KnowledgeQuestionsAreNotConversational(t *testing.T) {
	cases := []string{
		"What were the Q3 decisions from our last meeting?",
		"summarize the onboarding doc",
	}
	for _, q := range cases {
		if isConversational(q) {
			t.Errorf("isConversational(%q) = true, want false", q)
		}
	}
}
