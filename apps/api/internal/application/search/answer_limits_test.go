package search

import "testing"

// Answers used to stop mid-sentence at 512 tokens (the model's hidden thinking counts against the limit
// too, so the visible answer could be a hundred characters). The limit must leave room for a cited answer.
func TestAnswerMaxTokensLeavesRoomForACitedAnswer(t *testing.T) {
	if answerMaxTokens < 1500 {
		t.Fatalf("answerMaxTokens = %d: a cited answer plus the model's thinking needs at least 1500", answerMaxTokens)
	}
}
