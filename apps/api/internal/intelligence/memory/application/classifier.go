package application

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"company-brain/api/internal/intelligence/memory/commitment"
	"company-brain/api/internal/intelligence/memory/domain"
)

// LLMClassifierPort allows semantic classification of complex text when heuristics are inconclusive.
type LLMClassifierPort interface {
	Complete(ctx context.Context, prompt string) (string, error)
}

type ClassificationResult struct {
	Category   domain.PersonalCategory `json:"category"`
	Confidence float64                 `json:"confidence"`
	Rationale  string                  `json:"rationale"`
}

type TaxonomyClassifier struct {
	llm LLMClassifierPort
}

func NewTaxonomyClassifier(llm LLMClassifierPort) *TaxonomyClassifier {
	return &TaxonomyClassifier{llm: llm}
}

// Classify classifies arbitrary user text or captured content into one of the 7 personal categories.
func (c *TaxonomyClassifier) Classify(ctx context.Context, text string) ClassificationResult {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return ClassificationResult{
			Category:   domain.CategoryWhatIKnow,
			Confidence: 0.5,
			Rationale:  "empty content defaulted to what_i_know",
		}
	}

	lower := strings.ToLower(trimmed)

	// 1. Check Commitment ("What I promised")
	if detected, _ := commitment.DetectCommitment(trimmed); detected {
		return ClassificationResult{
			Category:   domain.CategoryWhatIPromised,
			Confidence: 0.95,
			Rationale:  "natural-language commitment detected",
		}
	}

	// 2. Check Action / Reminders ("What Breno is supposed to do")
	actionKeywords := []string{"remind me", "schedule", "notify me", "set an alarm", "todo:", "task:", "action item:", "follow up on"}
	for _, kw := range actionKeywords {
		if strings.Contains(lower, kw) {
			return ClassificationResult{
				Category:   domain.CategoryWhatToDo,
				Confidence: 0.90,
				Rationale:  fmt.Sprintf("action trigger keyword %q detected", kw),
			}
		}
	}

	// 3. Check Identity & Preferences ("Who I am")
	identityKeywords := []string{
		"my name is", "i prefer", "i like", "i dislike", "my favorite",
		"my timezone", "my birthday", "my partner", "my wife", "my husband",
		"my friend", "i live in", "call me", "my email is", "my phone",
	}
	for _, kw := range identityKeywords {
		if strings.Contains(lower, kw) {
			return ClassificationResult{
				Category:   domain.CategoryWhoIAm,
				Confidence: 0.90,
				Rationale:  fmt.Sprintf("identity/preference keyword %q detected", kw),
			}
		}
	}

	// 4. Check Active Work & Projects ("What I'm doing")
	doingKeywords := []string{
		"working on", "current sprint", "project roadmap", "sprint goal",
		"shipping today", "building the", "implementing", "deadline for",
		"in progress:", "actively developing",
	}
	for _, kw := range doingKeywords {
		if strings.Contains(lower, kw) {
			return ClassificationResult{
				Category:   domain.CategoryWhatImDoing,
				Confidence: 0.85,
				Rationale:  fmt.Sprintf("active project keyword %q detected", kw),
			}
		}
	}

	// 5. Check Past Events & Meetings ("What happened")
	happenedKeywords := []string{
		"meeting with", "call notes", "discussed with", "we agreed",
		"decided to", "yesterday we", "last week we", "retrospective", "sync notes",
	}
	for _, kw := range happenedKeywords {
		if strings.Contains(lower, kw) {
			return ClassificationResult{
				Category:   domain.CategoryWhatHappened,
				Confidence: 0.85,
				Rationale:  fmt.Sprintf("past event/meeting keyword %q detected", kw),
			}
		}
	}

	// 6. Check Habits & Learned Patterns ("What Breno learned")
	learnedKeywords := []string{
		"every morning i", "every week i", "habit:", "routine:",
		"whenever i", "usually i", "tend to", "pattern:",
	}
	for _, kw := range learnedKeywords {
		if strings.Contains(lower, kw) {
			return ClassificationResult{
				Category:   domain.CategoryWhatLearned,
				Confidence: 0.85,
				Rationale:  fmt.Sprintf("routine/habit keyword %q detected", kw),
			}
		}
	}

	// 7. Check Web knowledge / research / links ("What I know")
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
		strings.Contains(lower, "research:") || strings.Contains(lower, "summary:") ||
		strings.Contains(lower, "bookmark:") || strings.Contains(lower, "article:") {
		return ClassificationResult{
			Category:   domain.CategoryWhatIKnow,
			Confidence: 0.85,
			Rationale:  "web document/research content detected",
		}
	}

	// 8. LLM Semantic Classification fallback (if port available)
	if c.llm != nil {
		prompt := fmt.Sprintf(`Classify the following text into exactly one of these 7 personal cognitive memory categories:
- who_i_am (preferences, relationships, habits, profile)
- what_im_doing (active projects, tasks, goals)
- what_happened (meetings, conversations, decisions, past events)
- what_i_know (documents, websites, research, facts, notes)
- what_i_promised (commitments, follow-ups, promises)
- what_breno_learned (behavioral patterns, routines)
- what_breno_is_supposed_to_do (reminders, scheduled actions, automations)

Text: %q

Respond ONLY with valid JSON: {"category": "<one_of_the_above>", "rationale": "<brief_reason>"}`, trimmed)

		if resp, err := c.llm.Complete(ctx, prompt); err == nil {
			var parsed struct {
				Category  string `json:"category"`
				Rationale string `json:"rationale"`
			}
			if errUnmarshal := json.Unmarshal([]byte(resp), &parsed); errUnmarshal == nil && domain.ValidPersonalCategory(parsed.Category) {
				return ClassificationResult{
					Category:   domain.PersonalCategory(parsed.Category),
					Confidence: 0.80,
					Rationale:  parsed.Rationale,
				}
			}
		}
	}

	// Default fallback to "what_i_know"
	return ClassificationResult{
		Category:   domain.CategoryWhatIKnow,
		Confidence: 0.70,
		Rationale:  "general knowledge/note default",
	}
}
