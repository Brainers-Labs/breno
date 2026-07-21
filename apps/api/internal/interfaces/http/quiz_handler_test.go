package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/application/quiz"
	"github.com/google/uuid"
)

func newTestQuizHandler() *QuizHandler {
	return NewQuizHandler(quiz.NewService(nil, nil), "https://arvix.example")
}

func TestQuizHandler_GetQuiz_RequiresIdentity(t *testing.T) {
	h := newTestQuizHandler()
	req := withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/documents/x/quiz", nil), "id", uuid.New().String())
	rec := httptest.NewRecorder()

	h.GetQuiz(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestQuizHandler_GetQuiz_InvalidDocID(t *testing.T) {
	h := newTestQuizHandler()
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/documents/x/quiz", nil), "id", "not-a-uuid"), uuid.New())
	rec := httptest.NewRecorder()

	h.GetQuiz(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a malformed document id, got %d", rec.Code)
	}
}

func TestQuizHandler_GenerateQuiz_InvalidDocID(t *testing.T) {
	h := newTestQuizHandler()
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodPost, "/api/v1/documents/x/quiz/generate", nil), "id", "not-a-uuid"), uuid.New())
	rec := httptest.NewRecorder()

	h.GenerateQuiz(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a malformed document id, got %d", rec.Code)
	}
}

func TestQuizHandler_CreateQuestion_InvalidJSONBody(t *testing.T) {
	h := newTestQuizHandler()
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodPost, "/api/v1/documents/x/quiz/questions", bytes.NewBufferString("{not json")), "id", uuid.New().String()), uuid.New())
	rec := httptest.NewRecorder()

	h.CreateQuestion(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestQuizHandler_CreateShare_InvalidDocID(t *testing.T) {
	h := newTestQuizHandler()
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodPost, "/api/v1/documents/x/quiz/share", nil), "id", "not-a-uuid"), uuid.New())
	rec := httptest.NewRecorder()

	h.CreateShare(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a malformed document id, got %d", rec.Code)
	}
}

func TestWriteQuizError_MapsKnownErrorsToExpectedStatus(t *testing.T) {
	h := newTestQuizHandler()
	cases := []struct {
		err  error
		want int
	}{
		{quiz.ErrDocNotFound, http.StatusNotFound},
		{quiz.ErrNoContent, http.StatusUnprocessableEntity},
		{quiz.ErrQuizNotFound, http.StatusNotFound},
		{quiz.ErrShareNotFound, http.StatusNotFound},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.writeQuizError(rec, c.err)
		if rec.Code != c.want {
			t.Errorf("writeQuizError(%v): expected %d, got %d", c.err, c.want, rec.Code)
		}
	}
}
