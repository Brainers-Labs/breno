package prompts

import (
	"fmt"
	"strings"
)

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

// quizCoachSystemPrompt frames the model as a supportive tutor giving
// feedback on one answered question — a personal-learning-assistant layer
// on top of the plain correct/incorrect grading the SM-2 scheduler uses.
// Deliberately plain text, not JSON: this is ephemeral per-answer feedback
// shown once, never stored or parsed structurally.
const quizCoachSystemPrompt = `You are a supportive learning coach reviewing one answered quiz question. In 2-3 short sentences: briefly explain why the correct answer is right, and — if the learner didn't choose it — add one concrete tip for remembering it next time. Warm and encouraging, never condescending. No preamble, just the feedback.`

const quizCoachTaskPrompt = `Question: %s
Options: %s
Correct answer: %s
Learner's answer: %s
Result: %s`

// BuildQuizCoachPrompt builds the per-answer coaching prompt. correct is
// whether the learner's choice matched correctIndex — passed explicitly
// rather than recomputed, so the coaching copy always agrees with whatever
// the deterministic SM-2 grading already decided.
func BuildQuizCoachPrompt(question string, options []string, correctIndex, chosenIndex int, correct bool) Prompt {
	correctAnswer := "(unknown)"
	if correctIndex >= 0 && correctIndex < len(options) {
		correctAnswer = options[correctIndex]
	}
	chosenAnswer := "(no answer)"
	if chosenIndex >= 0 && chosenIndex < len(options) {
		chosenAnswer = options[chosenIndex]
	}
	result := "correct"
	if !correct {
		result = "incorrect"
	}
	return Prompt{
		System:  quizCoachSystemPrompt,
		User:    fmt.Sprintf(quizCoachTaskPrompt, question, strings.Join(options, " | "), correctAnswer, chosenAnswer, result),
		Version: Version,
	}
}
