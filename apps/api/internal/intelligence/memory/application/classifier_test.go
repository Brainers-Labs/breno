package application

import (
	"context"
	"testing"

	"company-brain/api/internal/intelligence/memory/domain"
)

func TestTaxonomyClassifier_Heuristics(t *testing.T) {
	classifier := NewTaxonomyClassifier(nil)
	ctx := context.Background()

	tests := []struct {
		input            string
		expectedCategory domain.PersonalCategory
	}{
		{
			input:            "I will send you the proposal tomorrow by 5pm",
			expectedCategory: domain.CategoryWhatIPromised,
		},
		{
			input:            "Remind me to call the accountant on Friday",
			expectedCategory: domain.CategoryWhatToDo,
		},
		{
			input:            "I prefer dark mode in all my applications and my timezone is GMT+1",
			expectedCategory: domain.CategoryWhoIAm,
		},
		{
			input:            "Currently working on the redesign of the auth module",
			expectedCategory: domain.CategoryWhatImDoing,
		},
		{
			input:            "Meeting with Sarah and Alex: we agreed on the Q4 deliverables",
			expectedCategory: domain.CategoryWhatHappened,
		},
		{
			input:            "Every morning I check github notifications before coffee",
			expectedCategory: domain.CategoryWhatLearned,
		},
		{
			input:            "https://arxiv.org/abs/2301.00000 - Interesting paper on vector quantization",
			expectedCategory: domain.CategoryWhatIKnow,
		},
	}

	for _, tc := range tests {
		res := classifier.Classify(ctx, tc.input)
		if res.Category != tc.expectedCategory {
			t.Errorf("input %q: expected category %s, got %s (rationale: %s)", tc.input, tc.expectedCategory, res.Category, res.Rationale)
		}
	}
}
