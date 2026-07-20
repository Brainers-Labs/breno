package prompts

import "fmt"

// quizSystemPrompt frames the model as a quiz writer producing strict JSON.
// Questions must be answerable from the given content alone — a quiz that
// tests outside knowledge would fail silently for the person taking it.
const quizSystemPrompt = `You are a quiz writer. You read a card's content and produce multiple-choice questions that test understanding of exactly that content — nothing else.

Return ONLY valid JSON, no prose, no code fences, matching exactly:
{
  "questions": [
    {
      "question": "a question answerable from the content below",
      "options": ["option A", "option B", "option C", "option D"],
      "correct_index": 0,
      "difficulty": "easy" | "medium" | "hard"
    }
  ]
}

Rules:
- Exactly 4 options per question, exactly one of which is correct.
- correct_index is 0-based and must point at the correct option.
- Never write a question the content doesn't actually support an answer to.
- Vary difficulty across the set rather than making every question the same.
- Do not repeat a question that already exists in the "existing questions" list below.`

const quizTaskPrompt = `Card title: %s

Content:
%s

Existing questions (do not repeat these):
%s

Write %d new multiple-choice questions.`

// BuildQuizPrompt builds the generation prompt for a card's quiz. existing
// is a newline-joined list of question text already on the quiz, so
// "Generate More" doesn't hand back duplicates.
func BuildQuizPrompt(title, content, existing string, count int) Prompt {
	if existing == "" {
		existing = "(none)"
	}
	return Prompt{
		System:  quizSystemPrompt,
		User:    fmt.Sprintf(quizTaskPrompt, title, content, existing, count),
		Version: Version,
	}
}
