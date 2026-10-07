package http

import (
	"encoding/json"
	"errors"
	"net/http"

	"company-brain/api/internal/application/quiz"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/shared/response"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type QuizHandler struct {
	svc *quiz.Service
	// publicBaseURL prefixes the token in the share response — the frontend
	// needs a full URL to copy/display, not just the bare token.
	publicBaseURL string
}

func NewQuizHandler(svc *quiz.Service, publicBaseURL string) *QuizHandler {
	return &QuizHandler{svc: svc, publicBaseURL: publicBaseURL}
}

func (h *QuizHandler) docID(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	return id, err == nil
}

func (h *QuizHandler) writeQuizError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, quiz.ErrDocNotFound):
		response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
	case errors.Is(err, quiz.ErrNoContent):
		response.Error(w, http.StatusUnprocessableEntity, "NO_CONTENT", err.Error(), nil)
	case errors.Is(err, quiz.ErrQuizNotFound):
		response.Error(w, http.StatusNotFound, "QUIZ_NOT_FOUND", err.Error(), nil)
	case errors.Is(err, quiz.ErrShareNotFound):
		response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
	default:
		response.Error(w, http.StatusInternalServerError, "QUIZ_FAILED", err.Error(), nil)
	}
}

// GetQuiz handles GET /api/v1/documents/{id}/quiz.
func (h *QuizHandler) GetQuiz(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	docID, ok := h.docID(r)
	if !ok {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid document id", nil)
		return
	}
	q, err := h.svc.GetQuiz(r.Context(), id.OrganizationID, docID)
	if err != nil {
		h.writeQuizError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, q, nil)
}

type generateQuizRequest struct {
	Count int `json:"count"`
}

// GenerateQuiz handles POST /api/v1/documents/{id}/quiz/generate — creates
// the quiz on first call, appends more questions on every call after.
func (h *QuizHandler) GenerateQuiz(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	docID, ok := h.docID(r)
	if !ok {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid document id", nil)
		return
	}
	var req generateQuizRequest
	_ = json.NewDecoder(r.Body).Decode(&req) // an empty body is fine — count defaults inside the service

	q, err := h.svc.Generate(r.Context(), id.OrganizationID, docID, req.Count)
	if err != nil {
		h.writeQuizError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, q, nil)
}

// CreateQuestion handles POST /api/v1/documents/{id}/quiz/questions.
func (h *QuizHandler) CreateQuestion(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	docID, ok := h.docID(r)
	if !ok {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid document id", nil)
		return
	}
	var req quiz.CreateQuestionInput
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid question payload", nil)
		return
	}
	q, err := h.svc.CreateQuestion(r.Context(), id.OrganizationID, docID, req)
	if err != nil {
		h.writeQuizError(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, q, nil)
}

// CreateShare handles POST /api/v1/documents/{id}/quiz/share — "Share Challenge".
func (h *QuizHandler) CreateShare(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	docID, ok := h.docID(r)
	if !ok {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid document id", nil)
		return
	}
	token, err := h.svc.CreateShare(r.Context(), id.OrganizationID, docID)
	if err != nil {
		h.writeQuizError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{
		"token": token,
		"url":   h.publicBaseURL + "/quiz/" + token,
	}, nil)
}

type recordReviewRequest struct {
	Correct bool `json:"correct"`
}

type coachRequest struct {
	ChosenIndex int  `json:"chosen_index"`
	Correct     bool `json:"correct"`
}

// RecordReview handles POST /api/v1/quiz/questions/{question_id}/review —
// one answered question from a quiz run, applied to its SM-2 schedule.
// Question-scoped rather than document-scoped because the review page runs
// due questions from many documents in one session.
func (h *QuizHandler) RecordReview(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	questionID, err := uuid.Parse(chi.URLParam(r, "question_id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid question id", nil)
		return
	}
	var req recordReviewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid review payload", nil)
		return
	}

	result, err := h.svc.RecordReview(r.Context(), id.OrganizationID, access.FromContext(r.Context()), questionID, req.Correct)
	if err != nil {
		if errors.Is(err, quiz.ErrQuestionNotFound) {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
			return
		}
		h.writeQuizError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, result, nil)
}

// Coach handles POST /api/v1/quiz/questions/{question_id}/coach — a short
// LLM explanation of the answered question, independent of and additional
// to RecordReview's deterministic SM-2 grading. A failure here is reported
// as a normal error (the frontend already recorded the review separately;
// missing coaching commentary isn't a data-loss risk).
func (h *QuizHandler) Coach(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	questionID, err := uuid.Parse(chi.URLParam(r, "question_id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid question id", nil)
		return
	}
	var req coachRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid coach payload", nil)
		return
	}

	feedback, err := h.svc.Coach(r.Context(), id.OrganizationID, access.FromContext(r.Context()), questionID, req.ChosenIndex, req.Correct)
	if err != nil {
		if errors.Is(err, quiz.ErrQuestionNotFound) {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
			return
		}
		h.writeQuizError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"feedback": feedback}, nil)
}

// ListDue handles GET /api/v1/quiz/due — the org's due questions across the
// whole library, for the review page.
func (h *QuizHandler) ListDue(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	due, err := h.svc.ListDue(r.Context(), id.OrganizationID, access.FromContext(r.Context()), 50)
	if err != nil {
		h.writeQuizError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"questions": due, "count": len(due)}, nil)
}

// GetSharedQuiz handles GET /api/v1/quiz/shared/{token} — public, no auth,
// no org scoping. The token is the entire access control (see migration 055).
func (h *QuizHandler) GetSharedQuiz(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	q, err := h.svc.GetSharedQuiz(r.Context(), token)
	if err != nil {
		h.writeQuizError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, q, nil)
}
