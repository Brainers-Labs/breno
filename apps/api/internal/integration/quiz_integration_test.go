package integration

import (
	"context"
	"os"
	"testing"

	aiProviders "company-brain/api/internal/ai/providers"
	"company-brain/api/internal/application/quiz"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// fakeQuizProvider returns canned question JSON so generation is exercised
// without a live LLM.
type fakeQuizProvider struct{ json string }

func (f *fakeQuizProvider) Generate(_ context.Context, _ aiProviders.GenerateRequest) (aiProviders.GenerateResponse, error) {
	return aiProviders.GenerateResponse{Content: f.json}, nil
}
func (f *fakeQuizProvider) Health(_ context.Context) error { return nil }
func (f *fakeQuizProvider) Name() string                   { return "fake" }

// TestQuiz_Lifecycle exercises PE Phase 5 against a live DB: generation
// appends questions from a card's summary, manual questions coexist with
// generated ones, a share token opens the quiz with no org scoping, and
// cross-org / no-content cases fail the way the reference product implies
// (an honest error, not a fabricated quiz).
func TestQuiz_Lifecycle(t *testing.T) {
	if os.Getenv("TEST_PG_DSN") == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	pool := testPool(t)
	client := &postgres.Client{Pool: pool}

	orgID := uuid.New()
	docID := uuid.New()
	emptyDocID := uuid.New()
	jobID := uuid.New()
	ctx := orgScope(orgID)
	t.Cleanup(func() {
		_, _ = pool.Exec(orgScope(orgID), `DELETE FROM quiz_shares WHERE quiz_id IN (SELECT id FROM quizzes WHERE org_id = $1)`, orgID)
		_, _ = pool.Exec(orgScope(orgID), `DELETE FROM quiz_questions WHERE org_id = $1`, orgID)
		_, _ = pool.Exec(orgScope(orgID), `DELETE FROM quizzes WHERE org_id = $1`, orgID)
		_, _ = pool.Exec(ctx, `DELETE FROM ai_analysis_results WHERE doc_id = $1`, docID)
		_, _ = pool.Exec(ctx, `DELETE FROM processing_jobs WHERE id = $1`, jobID)
		_, _ = pool.Exec(orgScope(orgID), `DELETE FROM documents WHERE org_id = $1`, orgID)
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID)
	})
	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1,'Quiz Org')`, orgID)
	mustExec(t, orgScope(orgID), pool, `INSERT INTO documents (id, org_id, title, content_hash, status) VALUES ($1,$2,'Second brain','deadbeef','completed')`, docID, orgID)
	mustExec(t, orgScope(orgID), pool, `INSERT INTO documents (id, org_id, title, content_hash, status) VALUES ($1,$2,'Still processing','cafebabe','processing')`, emptyDocID, orgID)
	mustExec(t, context.Background(), pool, `INSERT INTO processing_jobs (id, doc_id, status) VALUES ($1,$2,'completed')`, jobID, docID)
	mustExec(t, context.Background(), pool, `INSERT INTO ai_analysis_results (id, doc_id, job_id, summary) VALUES (gen_random_uuid(),$1,$2,'The enteric nervous system is called the second brain.')`, docID, jobID)

	provider := &fakeQuizProvider{json: "```json\n" + `{
		"questions": [
			{"question": "What is the enteric nervous system also called?", "options": ["The heart", "The second brain", "The spine", "The liver"], "correct_index": 1, "difficulty": "easy"},
			{"question": "   ", "options": ["a"], "correct_index": 0, "difficulty": "medium"}
		]
	}` + "\n```"}
	svc := quiz.NewService(client, provider)

	// A document with no summary yet has nothing to quiz on.
	if _, err := svc.Generate(ctx, orgID, emptyDocID, 5); err != quiz.ErrNoContent {
		t.Fatalf("expected ErrNoContent, got %v", err)
	}

	// Generate creates the quiz and drops the malformed second item.
	q, err := svc.Generate(ctx, orgID, docID, 5)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(q.Questions) != 1 {
		t.Fatalf("expected 1 valid question, got %d: %+v", len(q.Questions), q.Questions)
	}
	if q.Questions[0].CorrectIndex != 1 || q.Questions[0].Options[1] != "The second brain" {
		t.Fatalf("unexpected question: %+v", q.Questions[0])
	}
	if q.Questions[0].Source != "generated" || q.Questions[0].Status != "new" {
		t.Fatalf("unexpected metadata: %+v", q.Questions[0])
	}

	// A manual question is added to the same quiz, schedule flag reflected in status.
	manual, err := svc.CreateQuestion(ctx, orgID, docID, quiz.CreateQuestionInput{
		Question: "Manual question?", Options: []string{"Yes", "No"}, CorrectIndex: 0,
		Difficulty: "hard", ScheduleForReview: true,
	})
	if err != nil {
		t.Fatalf("create question: %v", err)
	}
	if len(manual.Questions) != 2 {
		t.Fatalf("expected 2 questions after manual add, got %d", len(manual.Questions))
	}
	var found bool
	for _, mq := range manual.Questions {
		if mq.Source == "manual" {
			found = true
			if mq.Status != "due" {
				t.Fatalf("expected manual scheduled question to be 'due', got %q", mq.Status)
			}
		}
	}
	if !found {
		t.Fatal("manual question not found in quiz")
	}

	// Cross-org read finds nothing.
	if _, err := svc.GetQuiz(ctx, uuid.New(), docID); err != quiz.ErrQuizNotFound {
		t.Fatalf("expected ErrQuizNotFound cross-org, got %v", err)
	}

	// Share Challenge: the token opens the quiz with no org scoping, and is stable across calls.
	token, err := svc.CreateShare(ctx, orgID, docID)
	if err != nil || token == "" {
		t.Fatalf("create share: %v (token=%q)", err, token)
	}
	token2, err := svc.CreateShare(ctx, orgID, docID)
	if err != nil || token2 != token {
		t.Fatalf("expected stable share token, got %q vs %q (err=%v)", token, token2, err)
	}
	shared, err := svc.GetSharedQuiz(ctx, token)
	if err != nil || len(shared.Questions) != 2 {
		t.Fatalf("get shared quiz: %v (n=%d)", err, len(shared.Questions))
	}
	if _, err := svc.GetSharedQuiz(ctx, "not-a-real-token"); err != quiz.ErrShareNotFound {
		t.Fatalf("expected ErrShareNotFound, got %v", err)
	}
}
