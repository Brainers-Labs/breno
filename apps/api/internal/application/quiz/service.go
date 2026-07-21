// Package quiz implements PE Phase 5 (retention & delight): turning a card's
// own content into a set of multiple-choice questions, generated on demand
// and grown with "Generate More" rather than produced once and frozen.
package quiz

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"company-brain/api/internal/ai/prompts"
	aiProviders "company-brain/api/internal/ai/providers"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

var (
	// ErrDocNotFound: the org has no such document.
	ErrDocNotFound = errors.New("document not found")
	// ErrNoContent: the document has no summary yet, so there is nothing to quiz on.
	ErrNoContent = errors.New("this card has no summary yet — it may still be processing")
	// ErrQuizNotFound: no quiz has been generated for this document yet.
	ErrQuizNotFound = errors.New("no quiz for this document yet")
	// ErrShareNotFound: the share token doesn't resolve to a quiz.
	ErrShareNotFound = errors.New("quiz link not found")
)

type Service struct {
	pg       *postgres.Client
	provider aiProviders.ModelProvider
}

func NewService(pg *postgres.Client, provider aiProviders.ModelProvider) *Service {
	return &Service{pg: pg, provider: provider}
}

type Question struct {
	ID                string     `json:"id"`
	Type              string     `json:"type"`
	Question          string     `json:"question"`
	Options           []string   `json:"options"`
	CorrectIndex      int        `json:"correct_index"`
	Difficulty        string     `json:"difficulty"`
	ScheduleForReview bool       `json:"schedule_for_review"`
	Status            string     `json:"status"`
	Source            string     `json:"source"`
	Repetitions       int        `json:"repetitions"`
	DueAt             *time.Time `json:"due_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
}

type Quiz struct {
	ID        string     `json:"id"`
	DocID     string     `json:"doc_id"`
	Questions []Question `json:"questions"`
	CreatedAt time.Time  `json:"created_at"`
}

// generated is the LLM's structured output for one generation call.
type generated struct {
	Questions []struct {
		Question     string   `json:"question"`
		Options      []string `json:"options"`
		CorrectIndex int      `json:"correct_index"`
		Difficulty   string   `json:"difficulty"`
	} `json:"questions"`
}

// docContent fetches the title and AI summary a quiz generates from. A
// document with no analysis yet (still processing, or extraction failed)
// has nothing to quiz on.
func (s *Service) docContent(ctx context.Context, orgID, docID uuid.UUID) (title, content string, err error) {
	err = s.pg.Pool.QueryRow(ctx, `
		SELECT d.title, COALESCE(a.summary, '')
		FROM documents d
		LEFT JOIN ai_analysis_results a ON a.doc_id = d.id
		WHERE d.id = $1 AND d.org_id = $2 AND d.deleted_at IS NULL`,
		docID, orgID,
	).Scan(&title, &content)
	if err != nil {
		return "", "", ErrDocNotFound
	}
	if strings.TrimSpace(content) == "" {
		return title, "", ErrNoContent
	}
	return title, content, nil
}

// getOrCreateQuiz returns the doc's quiz row, creating an empty one if none
// exists yet — generation always has a quiz to append questions to.
func (s *Service) getOrCreateQuiz(ctx context.Context, orgID, docID uuid.UUID) (quizID string, err error) {
	err = s.pg.Pool.QueryRow(ctx, `
		INSERT INTO quizzes (org_id, doc_id) VALUES ($1, $2)
		ON CONFLICT (doc_id) DO UPDATE SET doc_id = EXCLUDED.doc_id
		RETURNING id`, orgID, docID,
	).Scan(&quizID)
	return quizID, err
}

// Generate creates count new questions from the document's content and
// appends them to the doc's quiz (creating the quiz on first call). Existing
// questions are passed back to the model so it doesn't repeat itself.
func (s *Service) Generate(ctx context.Context, orgID, docID uuid.UUID, count int) (*Quiz, error) {
	if count <= 0 {
		count = 5
	}
	if count > 10 {
		count = 10 // one generation call stays a bounded, fast request
	}

	title, content, err := s.docContent(ctx, orgID, docID)
	if err != nil {
		return nil, err
	}

	quizID, err := s.getOrCreateQuiz(ctx, orgID, docID)
	if err != nil {
		return nil, fmt.Errorf("could not start quiz: %w", err)
	}

	existing, err := s.listQuestions(ctx, quizID)
	if err != nil {
		return nil, err
	}
	existingText := make([]string, len(existing))
	for i, q := range existing {
		existingText[i] = q.Question
	}

	if s.provider == nil {
		return nil, errors.New("no model provider configured")
	}
	p := prompts.BuildQuizPrompt(title, content, strings.Join(existingText, "\n"), count)
	resp, err := s.provider.Generate(ctx, aiProviders.GenerateRequest{
		SystemPrompt: p.System,
		UserPrompt:   p.User,
		MaxTokens:    2500,
		Temperature:  0.4,
		JSONMode:     true,
	})
	if err != nil {
		return nil, fmt.Errorf("quiz generation failed: %w", err)
	}

	var g generated
	if err := json.Unmarshal([]byte(stripJSONFences(resp.Content)), &g); err != nil {
		return nil, fmt.Errorf("could not parse generated questions: %w", err)
	}

	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	for _, q := range g.Questions {
		if strings.TrimSpace(q.Question) == "" || len(q.Options) < 2 {
			continue // a malformed item from the model is dropped, not fatal
		}
		difficulty := q.Difficulty
		if difficulty != "easy" && difficulty != "medium" && difficulty != "hard" {
			difficulty = "medium"
		}
		optionsJSON, _ := json.Marshal(q.Options)
		if _, err := tx.Exec(ctx, `
			INSERT INTO quiz_questions (quiz_id, org_id, question, options, correct_index, difficulty, source)
			VALUES ($1, $2, $3, $4, $5, $6, 'generated')`,
			quizID, orgID, strings.TrimSpace(q.Question), optionsJSON, q.CorrectIndex, difficulty,
		); err != nil {
			return nil, fmt.Errorf("could not save question: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return s.GetQuiz(ctx, orgID, docID)
}

// GetQuiz returns the doc's quiz with its questions, or ErrQuizNotFound if
// none has been generated yet.
func (s *Service) GetQuiz(ctx context.Context, orgID, docID uuid.UUID) (*Quiz, error) {
	var quiz Quiz
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT id, doc_id, created_at FROM quizzes WHERE doc_id = $1 AND org_id = $2`,
		docID, orgID,
	).Scan(&quiz.ID, &quiz.DocID, &quiz.CreatedAt)
	if err != nil {
		return nil, ErrQuizNotFound
	}
	questions, err := s.listQuestions(ctx, quiz.ID)
	if err != nil {
		return nil, err
	}
	if len(questions) == 0 {
		return nil, ErrQuizNotFound
	}
	quiz.Questions = questions
	return &quiz, nil
}

func (s *Service) listQuestions(ctx context.Context, quizID string) ([]Question, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT id, question_type, question, options, correct_index, difficulty, schedule_for_review, source, repetitions, due_at, created_at
		FROM quiz_questions WHERE quiz_id = $1 ORDER BY created_at`, quizID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	now := time.Now()
	out := make([]Question, 0)
	for rows.Next() {
		var q Question
		var optionsJSON []byte
		if err := rows.Scan(&q.ID, &q.Type, &q.Question, &optionsJSON, &q.CorrectIndex, &q.Difficulty, &q.ScheduleForReview, &q.Source, &q.Repetitions, &q.DueAt, &q.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(optionsJSON, &q.Options)
		// Status is computed from real SM-2 scheduling state (056): a
		// question enters the rotation when it's first answered (or was
		// flagged at creation), is "due" once its review date arrives, and
		// "scheduled" while it waits.
		switch {
		case q.DueAt == nil:
			q.Status = "new"
		case !q.DueAt.After(now):
			q.Status = "due"
		default:
			q.Status = "scheduled"
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// CreateQuestionInput is a manually-authored question (the Create-Question modal).
type CreateQuestionInput struct {
	Question          string   `json:"question"`
	Options           []string `json:"options"`
	CorrectIndex      int      `json:"correct_index"`
	Difficulty        string   `json:"difficulty"`
	ScheduleForReview bool     `json:"schedule_for_review"`
}

// CreateQuestion adds a manual question, creating the quiz if this is the
// card's first question of any kind.
func (s *Service) CreateQuestion(ctx context.Context, orgID, docID uuid.UUID, in CreateQuestionInput) (*Quiz, error) {
	if strings.TrimSpace(in.Question) == "" {
		return nil, errors.New("question text is required")
	}
	if len(in.Options) < 2 {
		return nil, errors.New("at least two answer options are required")
	}
	if in.CorrectIndex < 0 || in.CorrectIndex >= len(in.Options) {
		return nil, errors.New("correct_index is out of range")
	}
	difficulty := in.Difficulty
	if difficulty != "easy" && difficulty != "medium" && difficulty != "hard" {
		difficulty = "medium"
	}

	// A manual question doesn't need the document to have a summary yet —
	// only generation does — so this only has to confirm the doc is the
	// caller's own.
	var exists bool
	if err := s.pg.Pool.QueryRow(ctx, `SELECT true FROM documents WHERE id = $1 AND org_id = $2 AND deleted_at IS NULL`, docID, orgID).Scan(&exists); err != nil {
		return nil, ErrDocNotFound
	}

	quizID, err := s.getOrCreateQuiz(ctx, orgID, docID)
	if err != nil {
		return nil, fmt.Errorf("could not start quiz: %w", err)
	}

	optionsJSON, _ := json.Marshal(in.Options)
	// "Schedule for review" at creation enrolls the question in the SM-2
	// rotation immediately (due now) rather than waiting for a first answer.
	var dueAt *time.Time
	if in.ScheduleForReview {
		now := time.Now()
		dueAt = &now
	}
	if _, err := s.pg.Pool.Exec(ctx, `
		INSERT INTO quiz_questions (quiz_id, org_id, question, options, correct_index, difficulty, schedule_for_review, due_at, source)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'manual')`,
		quizID, orgID, strings.TrimSpace(in.Question), optionsJSON, in.CorrectIndex, difficulty, in.ScheduleForReview, dueAt,
	); err != nil {
		return nil, fmt.Errorf("could not save question: %w", err)
	}

	return s.GetQuiz(ctx, orgID, docID)
}

// CreateShare mints (or returns the existing) public share token for a doc's
// quiz — "Share Challenge".
func (s *Service) CreateShare(ctx context.Context, orgID, docID uuid.UUID) (string, error) {
	var quizID string
	if err := s.pg.Pool.QueryRow(ctx, `SELECT id FROM quizzes WHERE doc_id = $1 AND org_id = $2`, docID, orgID).Scan(&quizID); err != nil {
		return "", ErrQuizNotFound
	}

	var existing string
	if err := s.pg.Pool.QueryRow(ctx, `SELECT token FROM quiz_shares WHERE quiz_id = $1 ORDER BY created_at LIMIT 1`, quizID).Scan(&existing); err == nil {
		return existing, nil
	}

	token, err := randomToken()
	if err != nil {
		return "", err
	}
	if _, err := s.pg.Pool.Exec(ctx, `INSERT INTO quiz_shares (token, quiz_id) VALUES ($1, $2)`, token, quizID); err != nil {
		return "", fmt.Errorf("could not create share link: %w", err)
	}
	return token, nil
}

// GetSharedQuiz resolves a public share token — no org scoping, this is the
// unauthenticated "Share Challenge" read path.
func (s *Service) GetSharedQuiz(ctx context.Context, token string) (*Quiz, error) {
	var quiz Quiz
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT q.id, q.doc_id, q.created_at
		FROM quiz_shares s JOIN quizzes q ON q.id = s.quiz_id
		WHERE s.token = $1`, token,
	).Scan(&quiz.ID, &quiz.DocID, &quiz.CreatedAt)
	if err != nil {
		return nil, ErrShareNotFound
	}
	questions, err := s.listQuestions(ctx, quiz.ID)
	if err != nil {
		return nil, err
	}
	quiz.Questions = questions
	return &quiz, nil
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// stripJSONFences removes ```json ... ``` wrappers some models add despite
// the JSON-mode request. Mirrors meetings.stripJSONFences (kept package-local
// rather than shared to avoid a cross-package dependency for one helper).
func stripJSONFences(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}
