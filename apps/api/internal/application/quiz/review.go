package quiz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"company-brain/api/internal/ai/prompts"
	aiProviders "company-brain/api/internal/ai/providers"
	"company-brain/api/internal/governance/access"
	"github.com/google/uuid"
)

// ErrQuestionNotFound: the org has no such question, or its document is one
// the caller may not read.
var ErrQuestionNotFound = errors.New("question not found")

// readableQuestion is the question-scoped read gate: a quiz question is only
// as readable as the document it was generated from (access.DocReadPredicate
// — spaces, sensitivity labels, private items). $1 question, $2 org, $3/$4
// the caller's user / roles.
var readableQuestion = `EXISTS (SELECT 1 FROM quizzes q JOIN documents d ON d.id = q.doc_id
	WHERE q.id = qq.quiz_id AND d.deleted_at IS NULL AND ` + access.DocReadPredicate("d", 3, 4) + `)`

// ReviewResult is what a recorded answer returns to the caller — enough for
// the UI to say "back in 6 days" without re-fetching the quiz.
type ReviewResult struct {
	QuestionID   string    `json:"question_id"`
	Correct      bool      `json:"correct"`
	Repetitions  int       `json:"repetitions"`
	IntervalDays float64   `json:"interval_days"`
	DueAt        time.Time `json:"due_at"`
}

// RecordReview applies one answered question to its SM-2 state. Every answer
// in a quiz run lands here — answering is what enrolls a question in the
// review rotation; there is no separate opt-in step to forget.
//
// The read and write are org-scoped: a forged question id from another
// tenant is a not-found, never a cross-tenant write.
func (s *Service) RecordReview(ctx context.Context, orgID uuid.UUID, caller access.Caller, questionID uuid.UUID, correct bool) (*ReviewResult, error) {
	var state ReviewState
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT qq.ease_factor, qq.interval_days, qq.repetitions
		FROM quiz_questions qq WHERE qq.id = $1 AND qq.org_id = $2 AND `+readableQuestion,
		questionID, orgID, caller.UserArg(), caller.RolesArg(),
	).Scan(&state.EaseFactor, &state.IntervalDays, &state.Repetitions)
	if err != nil {
		return nil, ErrQuestionNotFound
	}

	now := time.Now()
	next, dueAt := NextReview(state, correct, now)

	if _, err := s.pg.Pool.Exec(ctx, `
		UPDATE quiz_questions
		SET ease_factor = $1, interval_days = $2, repetitions = $3, due_at = $4, last_reviewed_at = $5
		WHERE id = $6 AND org_id = $7`,
		next.EaseFactor, next.IntervalDays, next.Repetitions, dueAt, now, questionID, orgID,
	); err != nil {
		return nil, fmt.Errorf("could not record review: %w", err)
	}

	return &ReviewResult{
		QuestionID:   questionID.String(),
		Correct:      correct,
		Repetitions:  next.Repetitions,
		IntervalDays: next.IntervalDays,
		DueAt:        dueAt,
	}, nil
}

// Coach returns a short, warm explanation of an answered question — the
// personal-learning-assistant layer on top of SM-2's plain correct/incorrect
// grading (review.go's RecordReview), which stays deterministic and
// unchanged. This is a second, independent call; a failure here never
// blocks recording the review itself.
func (s *Service) Coach(ctx context.Context, orgID uuid.UUID, caller access.Caller, questionID uuid.UUID, chosenIndex int, correct bool) (string, error) {
	if s.provider == nil {
		return "", errors.New("no model provider configured")
	}

	var question string
	var optionsJSON []byte
	var correctIndex int
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT qq.question, qq.options, qq.correct_index
		FROM quiz_questions qq WHERE qq.id = $1 AND qq.org_id = $2 AND `+readableQuestion,
		questionID, orgID, caller.UserArg(), caller.RolesArg(),
	).Scan(&question, &optionsJSON, &correctIndex)
	if err != nil {
		return "", ErrQuestionNotFound
	}
	var options []string
	_ = json.Unmarshal(optionsJSON, &options)

	p := prompts.BuildQuizCoachPrompt(question, options, correctIndex, chosenIndex, correct)
	resp, err := s.provider.Generate(ctx, aiProviders.GenerateRequest{
		SystemPrompt: p.System,
		UserPrompt:   p.User,
		MaxTokens:    150,
		Temperature:  0.5,
	})
	if err != nil {
		return "", fmt.Errorf("coaching feedback failed: %w", err)
	}
	return resp.Content, nil
}

// DueQuestion is one review-rotation entry, carrying its document so the
// review page can group by card and link back to it.
type DueQuestion struct {
	Question
	DocID    string `json:"doc_id"`
	DocTitle string `json:"doc_title"`
	// EaseFactor is the SM-2 state's own difficulty signal (starts at 2.5,
	// drops when answers are wrong) — the "weak topics" personalization
	// surface (session PE follow-up item 7) reads this per-document,
	// without a new analytics subsystem.
	EaseFactor float64 `json:"ease_factor"`
}

// ListDue returns the org's due questions across the library the caller may
// read (access.DocReadPredicate on each question's document), most overdue
// first — the "what should I review today" query. The limit keeps a
// long-neglected backlog from becoming an unbounded page.
func (s *Service) ListDue(ctx context.Context, orgID uuid.UUID, caller access.Caller, limit int) ([]DueQuestion, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT qq.id, qq.question_type, qq.question, qq.options, qq.correct_index,
		       qq.difficulty, qq.source, qq.created_at, qq.due_at,
		       q.doc_id, d.title, qq.ease_factor
		FROM quiz_questions qq
		JOIN quizzes q ON q.id = qq.quiz_id
		JOIN documents d ON d.id = q.doc_id AND d.deleted_at IS NULL
		WHERE qq.org_id = $1 AND qq.due_at IS NOT NULL AND qq.due_at <= CURRENT_TIMESTAMP
		  AND `+access.DocReadPredicate("d", 3, 4)+`
		ORDER BY qq.due_at ASC
		LIMIT $2`, orgID, limit, caller.UserArg(), caller.RolesArg())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]DueQuestion, 0)
	for rows.Next() {
		var dq DueQuestion
		var optionsJSON []byte
		var dueAt time.Time
		if err := rows.Scan(&dq.ID, &dq.Type, &dq.Question.Question, &optionsJSON, &dq.CorrectIndex,
			&dq.Difficulty, &dq.Source, &dq.CreatedAt, &dueAt, &dq.DocID, &dq.DocTitle, &dq.EaseFactor); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(optionsJSON, &dq.Options)
		dq.Status = "due"
		dq.DueAt = &dueAt
		out = append(out, dq)
	}
	return out, rows.Err()
}
