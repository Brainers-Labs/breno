package http

import (
	"encoding/json"
	"net/http"
	"strconv"

	"company-brain/api/internal/application/dto"
	"company-brain/api/internal/application/search"
	domain "company-brain/api/internal/domain/search"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

// orgFromRequest resolves the tenant scope from the authenticated identity.
// Search endpoints must never run without one.
func orgFromRequest(r *http.Request) (string, bool) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		return "", false
	}
	return reqCtx.Identity.OrganizationID.String(), true
}

// mustParseOrg returns the authenticated org and actor UUIDs from the
// request. orgID is pre-validated by orgFromRequest (it comes from a parsed
// uuid), so parse errors yield uuid.Nil defensively.
func mustParseOrg(orgID string, r *http.Request) (org uuid.UUID, actor uuid.UUID) {
	org, _ = uuid.Parse(orgID)
	if reqCtx := types.FromContext(r.Context()); reqCtx != nil && reqCtx.Identity != nil {
		actor = reqCtx.Identity.UserID
	}
	return org, actor
}

type SearchHandler struct {
	answerService *search.AnswerService
	retriever     *search.HybridRetriever
	analyzer      *search.QueryAnalyzer
	repo          domain.SearchRepository
}

func NewSearchHandler(
	answerService *search.AnswerService,
	retriever *search.HybridRetriever,
	analyzer *search.QueryAnalyzer,
	repo domain.SearchRepository,
) *SearchHandler {
	return &SearchHandler{
		answerService: answerService,
		retriever:     retriever,
		analyzer:      analyzer,
		repo:          repo,
	}
}

func (h *SearchHandler) Ask(w http.ResponseWriter, r *http.Request) {
	var req dto.SearchAskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error(), nil)
		return
	}

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	entry, chunks, err := h.answerService.Ask(r.Context(), orgID, req.Question, req.Mode)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	var suggestions []string
	if len(entry.RetrievedEntities) > 0 {
		ent := entry.RetrievedEntities[0]
		suggestions = []string{
			"Who owns " + ent + "?",
			"Which policies mention " + ent + "?",
			"Which systems depend on " + ent + "?",
		}
	} else {
		suggestions = []string{
			"What is our data retention policy?",
			"Who owns platform infrastructure?",
			"List active projects in Engineering.",
		}
	}

	evidenceDTOs := []*dto.CandidateDTO{}
	for _, c := range chunks {
		evidenceDTOs = append(evidenceDTOs, &dto.CandidateDTO{
			ChunkID:         c.ChunkID,
			DocumentID:      c.DocumentID,
			Text:            c.Text,
			Method:          c.Method,
			SemanticScore:   c.SemanticScore,
			KeywordScore:    c.KeywordScore,
			GraphScore:      c.GraphScore,
			FreshnessScore:  c.FreshnessScore,
			ConfidenceScore: c.ConfidenceScore,
			FinalScore:      c.FinalScore,
		})
	}

	data := &dto.SearchAnswerData{
		Answer:           entry.Answer,
		Confidence:       entry.Confidence,
		SearchMode:       entry.SearchMode,
		PromptVersion:    entry.PromptVersion,
		ModelVersion:     entry.ModelVersion,
		RetrievalVersion: entry.RetrievalVersion,
		ProcessingTimeMs: entry.ProcessingTimeMs,
		Evidence:         evidenceDTOs,
		HistoryID:        entry.ID,
		Suggestions:      suggestions,
	}

	response.JSON(w, http.StatusOK, data, nil)
}

func (h *SearchHandler) Query(w http.ResponseWriter, r *http.Request) {
	var req dto.SearchQueryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error(), nil)
		return
	}

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	sq, err := h.analyzer.Analyze(r.Context(), req.Query)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	sq.OrgID = orgID
	if req.Mode != "" {
		sq.SearchMode = req.Mode
	}

	candidates, err := h.retriever.Retrieve(r.Context(), sq)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	data := []*dto.CandidateDTO{}
	for _, c := range candidates {
		data = append(data, &dto.CandidateDTO{
			ChunkID:         c.ChunkID,
			DocumentID:      c.DocumentID,
			Text:            c.Text,
			Method:          c.Method,
			SemanticScore:   c.SemanticScore,
			KeywordScore:    c.KeywordScore,
			GraphScore:      c.GraphScore,
			FreshnessScore:  c.FreshnessScore,
			ConfidenceScore: c.ConfidenceScore,
			FinalScore:      c.FinalScore,
		})
	}

	response.JSON(w, http.StatusOK, data, nil)
}

func (h *SearchHandler) Feedback(w http.ResponseWriter, r *http.Request) {
	var req dto.SearchFeedbackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error(), nil)
		return
	}

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	err := h.repo.UpdateFeedback(r.Context(), orgID, req.HistoryID, req.Rating)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{"success": true}, nil)
}

func (h *SearchHandler) History(w http.ResponseWriter, r *http.Request) {
	limitStr := r.URL.Query().Get("limit")
	limit := 20
	if val, err := strconv.Atoi(limitStr); err == nil && val > 0 {
		limit = val
	}

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	entries, err := h.repo.GetHistory(r.Context(), orgID, limit)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, entries, nil)
}

func (h *SearchHandler) Suggestions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	sq, err := h.analyzer.Analyze(r.Context(), q)
	var suggestions []string
	if err == nil && len(sq.Entities) > 0 {
		ent := sq.Entities[0]
		suggestions = []string{
			"Who owns " + ent + "?",
			"Which policies mention " + ent + "?",
			"Which systems depend on " + ent + "?",
		}
	} else {
		suggestions = []string{
			"What is our data retention policy?",
			"Who owns platform infrastructure?",
			"List active projects in Engineering.",
		}
	}

	response.JSON(w, http.StatusOK, suggestions, nil)
}
