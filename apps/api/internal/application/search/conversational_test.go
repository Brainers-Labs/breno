package search

import "testing"

// TestIsConversational_GreetingAddressedByName covers a reported bug: "Hello
// Breno" fell through to the canned evidence-first refusal because the
// greeting regex only matched a bare greeting with nothing else, and
// "breno" broke the end-of-string anchor.
func TestIsConversational_GreetingAddressedByName(t *testing.T) {
	cases := []string{
		"Hello breno",
		"hello, breno!",
		"Hey Breno",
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

// TestIsConversational_CapabilityQuestions covers a second reported gap:
// "can you search the web" got the same blunt refusal because it matched
// neither the greeting regex nor the fixed phrase list. Breno should answer
// any question about its own capabilities, not just an enumerated set of
// exact phrasings.
func TestIsConversational_CapabilityQuestions(t *testing.T) {
	cases := []string{
		"can you search the web",
		"Can you search the web?",
		"do you have access to Slack",
		"are you able to read PDFs",
		"will you remember this tomorrow",
		"what are you capable of",
		"what features does breno have",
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
