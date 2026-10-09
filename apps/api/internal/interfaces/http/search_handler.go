package http

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"company-brain/api/internal/application/dto"
	"company-brain/api/internal/application/provenance"
	"company-brain/api/internal/application/search"
	domain "company-brain/api/internal/domain/search"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/metering"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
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

// Flags is the narrow feature-flag surface the handler needs (the H5.3
// service satisfies it); unknown flags fail closed, which keeps streaming
// dark until explicitly enabled per org.
type Flags interface {
	IsEnabled(ctx context.Context, orgID, flagKey string) bool
}

// AskBilling is the pre-check surface for refusing to even start generating
// an answer for a workspace that can't afford one (ADR-014). The real charge
// happens inside AnswerService once the answer actually succeeds — this is
// only the "don't waste the model call" early-out.
type AskBilling interface {
	Balance(ctx context.Context, orgID uuid.UUID) (int64, error)
}

// SetLearningService wires answer-feedback learning (P4).
func (h *SearchHandler) SetLearningService(l *search.LearningService) { h.learning = l }

type SearchHandler struct {
	answerService *search.AnswerService
	retriever     *search.HybridRetriever
	analyzer      *search.QueryAnalyzer
	repo          domain.SearchRepository
	flags         Flags
	meterSvc      *metering.Service
	learning      *search.LearningService // optional — P4 learning loop
	billing       AskBilling
	provenance    SourceLookup // optional — citation provenance (M5)
	titles        ItemTitles   // optional — a search result names the item it came from
}

// ItemTitles resolves document titles in one query, so a result row can carry
// the item's name instead of only the passage that matched.
type ItemTitles interface {
	TitlesByIDs(ctx context.Context, caller access.Caller, ids []string) (map[string]string, error)
}

// SetItemTitles makes every search result carry its document's title.
func (h *SearchHandler) SetItemTitles(t ItemTitles) { h.titles = t }

// itemURL is the app-relative link to an item. Relative on purpose: the API
// does not know which origin the client reached it through, and the web app
// serves /knowledge/<id> itself.
func itemURL(docID string) string {
	if docID == "" {
		return ""
	}
	return "/knowledge/" + docID
}

// filterArgs builds the retrieval filters from the wire shape. An unparseable
// date is refused rather than silently dropped — quietly ignoring a date range
// would answer from the whole corpus while the client shows "last week".
func filtersToDomain(f *dto.SearchFilters) (*domain.Filters, error) {
	if f == nil {
		return nil, nil
	}
	out := &domain.Filters{
		SpaceIDs:        f.SpaceIDs,
		SourceProviders: f.SourceProviders,
		SourceTypes:     f.SourceTypes,
		MimeTypes:       f.MimeTypes,
		Tags:            f.Tags,
		OwnerIDs:        f.OwnerIDs,
		Visibility:      f.Visibility,
	}
	for _, d := range []struct {
		raw  string
		dest **time.Time
	}{{f.DateFrom, &out.DateFrom}, {f.DateTo, &out.DateTo}} {
		if d.raw == "" {
			continue
		}
		t, err := parseFilterTime(d.raw)
		if err != nil {
			return nil, err
		}
		*d.dest = &t
	}
	return out, nil
}

// parseFilterTime accepts a date (YYYY-MM-DD) or a full RFC 3339 timestamp.
// A bare date covers the whole day: date_to=2026-03-01 means through the end
// of March 1st, not midnight at its start.
func parseFilterTime(raw string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("dates must be YYYY-MM-DD or RFC 3339, got %q", raw)
	}
	return t, nil
}

// candidateDTOs maps retrieval candidates to the wire shape, resolving the
// title of each candidate's document in one query.
func (h *SearchHandler) candidateDTOs(ctx context.Context, candidates []*domain.RetrievalCandidate, sources map[string]*dto.SourceRef) []*dto.CandidateDTO {
	titles := map[string]string{}
	if h.titles != nil && len(candidates) > 0 {
		ids := make([]string, 0, len(candidates))
		for _, c := range candidates {
			ids = append(ids, c.DocumentID)
		}
		got, err := h.titles.TitlesByIDs(ctx, access.FromContext(ctx), ids)
		if err != nil {
			// Degrade to untitled results rather than failing the search:
			// the passage and the link are still correct.
			slog.Warn("search result titles unavailable", "error", err)
		} else {
			titles = got
		}
	}

	out := make([]*dto.CandidateDTO, 0, len(candidates))
	for _, c := range candidates {
		out = append(out, &dto.CandidateDTO{
			ChunkID:         c.ChunkID,
			DocumentID:      c.DocumentID,
			Title:           titles[c.DocumentID],
			URL:             itemURL(c.DocumentID),
			Text:            c.Text,
			Method:          c.Method,
			SemanticScore:   c.SemanticScore,
			KeywordScore:    c.KeywordScore,
			GraphScore:      c.GraphScore,
			FreshnessScore:  c.FreshnessScore,
			ConfidenceScore: c.ConfidenceScore,
			FinalScore:      c.FinalScore,
			Source:          sources[c.DocumentID],
		})
	}
	return out
}

// SourceLookup resolves where cited items came from (*provenance.Store).
type SourceLookup interface {
	Lookup(ctx context.Context, orgID string, docIDs []string) (map[string]provenance.Source, error)
}

// SetProvenance makes every citation carry its item's source (provider,
// connection, link, author, last change).
func (h *SearchHandler) SetProvenance(p SourceLookup) { h.provenance = p }

// citationSources is the provenance of each cited document. The candidates
// already passed the read rule, so only readable items are looked up.
func (h *SearchHandler) citationSources(ctx context.Context, orgID string, chunks []*domain.RetrievalCandidate) map[string]*dto.SourceRef {
	out := map[string]*dto.SourceRef{}
	if h.provenance == nil || len(chunks) == 0 {
		return out
	}
	ids := make([]string, 0, len(chunks))
	for _, c := range chunks {
		ids = append(ids, c.DocumentID)
	}
	srcs, err := h.provenance.Lookup(ctx, orgID, ids)
	if err != nil {
		slog.Warn("citation provenance unavailable", "error", err)
		return out
	}
	for id, src := range srcs {
		out[id] = src.Ref()
	}
	return out
}

// SetFlags wires progressive-delivery gating (optional; nil keeps every
// gated feature off).
func (h *SearchHandler) SetFlags(f Flags) { h.flags = f }

// SetBilling wires the pre-generation balance check — safe to never call
// (billing stays off, same as every other optional integration).
func (h *SearchHandler) SetBilling(b AskBilling) { h.billing = b }

// refuseIfBroke reports whether the workspace can't afford even the
// cheapest answer, writing the refusal response itself when true.
func (h *SearchHandler) refuseIfBroke(w http.ResponseWriter, r *http.Request, orgID uuid.UUID) bool {
	if h.billing == nil {
		return false
	}
	bal, err := h.billing.Balance(r.Context(), orgID)
	if err != nil || bal >= 1 {
		return false
	}
	response.Error(w, http.StatusPaymentRequired, "INSUFFICIENT_COINS", "This workspace is out of coins — buy more to keep asking Breno.", nil)
	return true
}

func NewSearchHandler(
	answerService *search.AnswerService,
	retriever *search.HybridRetriever,
	analyzer *search.QueryAnalyzer,
	repo domain.SearchRepository,
	meterSvc *metering.Service,
) *SearchHandler {
	return &SearchHandler{
		answerService: answerService,
		retriever:     retriever,
		analyzer:      analyzer,
		repo:          repo,
		meterSvc:      meterSvc,
	}
}

// RegisterRoutes mounts /search (shared by the server and the public-API
// drift test). POST /query, POST /ask and GET /ask/stream are part of the
// public token API (middleware.PublicAPIRoutes).
func (h *SearchHandler) RegisterRoutes(r chi.Router) {
	r.Post("/ask", h.Ask)
	r.Get("/ask/stream", h.AskStream)
	r.Post("/query", h.Query)
	r.Post("/feedback", h.Feedback)
	r.Get("/history", h.History)
	r.Get("/conversations", h.ListConversations)
	r.Get("/conversations/{id}", h.GetConversation)
	r.Get("/suggestions", h.Suggestions)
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

	if allowed, _, err := h.meterSvc.CheckCap(r.Context(), orgID, "chat"); err != nil {
		// Log and default allow
	} else if !allowed {
		response.Error(w, http.StatusTooManyRequests, "PLAN_LIMIT", "You have reached the daily question limit on the Solo plan. Move to the Team plan for unlimited questions.", nil)
		return
	}

	filters, err := filtersToDomain(req.Filters)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error(), nil)
		return
	}

	orgUUID, userID := mustParseOrg(orgID, r)
	if h.refuseIfBroke(w, r, orgUUID) {
		return
	}

	entry, chunks, err := h.answerService.Ask(r.Context(), orgID, req.Question, req.Mode, req.Sources, req.DocumentID, filters, userID.String(), req.ConversationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, h.buildAnswerData(r.Context(), entry, chunks, h.citationSources(r.Context(), orgID, chunks)), nil)
}

// buildAnswerData maps a pipeline result to the wire DTO — shared by the
// blocking Ask response and the streaming done event, so both deliver an
// identical final payload.
func (h *SearchHandler) buildAnswerData(ctx context.Context, entry *domain.SearchHistoryEntry, chunks []*domain.RetrievalCandidate, sources map[string]*dto.SourceRef) *dto.SearchAnswerData {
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

	evidenceDTOs := h.candidateDTOs(ctx, chunks, sources)

	return &dto.SearchAnswerData{
		Answer:               entry.Answer,
		Confidence:           entry.Confidence,
		SearchMode:           entry.SearchMode,
		PromptVersion:        entry.PromptVersion,
		ModelVersion:         entry.ModelVersion,
		RetrievalVersion:     entry.RetrievalVersion,
		ProcessingTimeMs:     entry.ProcessingTimeMs,
		InsufficientEvidence: entry.InsufficientEvidence,
		Context:              entry.Context,
		Evidence:             evidenceDTOs,
		HistoryID:            entry.ID,
		Suggestions:          suggestions,
	}
}

// AskStream handles GET /search/ask/stream?question=…&mode=… — the SSE
// variant of Ask (R3). Generation tokens arrive as `chunk` events; one
// terminal `done` event carries the same SearchAnswerData the blocking
// endpoint returns, produced AFTER the grounding audit — the client's final
// state is trust-gated exactly like the non-streaming path. Gated by the
// org-scoped streaming_answers feature flag, which fails closed.
func (h *SearchHandler) AskStream(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	if allowed, _, err := h.meterSvc.CheckCap(r.Context(), orgID, "chat"); err != nil {
		// Log and default allow
	} else if !allowed {
		response.Error(w, http.StatusTooManyRequests, "PLAN_LIMIT", "You have reached the daily question limit on the Solo plan. Move to the Team plan for unlimited questions.", nil)
		return
	}

	if h.flags == nil || !h.flags.IsEnabled(r.Context(), orgID, "streaming_answers") {
		response.Error(w, http.StatusForbidden, "FEATURE_DISABLED", "streaming answers are not enabled for this organization", nil)
		return
	}
	question := r.URL.Query().Get("question")
	if question == "" {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "question is required", nil)
		return
	}
	mode := r.URL.Query().Get("mode")
	sources := r.URL.Query().Get("sources")
	documentID := r.URL.Query().Get("document_id")
	conversationID := r.URL.Query().Get("conversation_id")
	// Filters arrive as repeated query parameters (?space_id=…&space_id=…,
	// ?source=slack, ?date_from=2026-01-01). A GET carries no body, so this is
	// the streaming endpoint's only shape for them — and it stays the same one
	// the non-streaming POST accepts, expressed as form fields.
	filters, err := streamFilters(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error(), nil)
		return
	}
	orgUUID, userID := mustParseOrg(orgID, r)
	if h.refuseIfBroke(w, r, orgUUID) {
		return
	}

	flusher, canFlush := w.(http.Flusher)
	if !canFlush {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "streaming unsupported", nil)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")

	writeEvent := func(event string, payload interface{}) {
		data, err := json.Marshal(payload)
		if err != nil {
			return
		}
		_, _ = w.Write([]byte("event: " + event + "\ndata: " + string(data) + "\n\n"))
		flusher.Flush()
	}

	entry, chunks, err := h.answerService.AskStream(r.Context(), orgID, question, mode, sources, documentID, filters, func(text string) {
		writeEvent("chunk", map[string]string{"text": text})
	}, userID.String(), conversationID)
	if err != nil {
		writeEvent("error", map[string]string{"message": err.Error()})
		return
	}
	writeEvent("done", h.buildAnswerData(r.Context(), entry, chunks, h.citationSources(r.Context(), orgID, chunks)))
}

// streamFilters reads the filter set from a streaming request's query string.
// Repeat the parameter for a set (?source_types=note&source_types=link).
func streamFilters(r *http.Request) (*domain.Filters, error) {
	q := r.URL.Query()
	f := &dto.SearchFilters{
		SpaceIDs:        q["space_id"],
		SourceProviders: q["source_provider"],
		SourceTypes:     q["source_type"],
		MimeTypes:       q["mime_type"],
		Tags:            q["tag"],
		OwnerIDs:        q["owner_id"],
		Visibility:      q["visibility"],
	}
	if v := q.Get("date_from"); v != "" {
		f.DateFrom = v
	}
	if v := q.Get("date_to"); v != "" {
		f.DateTo = v
	}
	return filtersToDomain(f)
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
	filters, err := filtersToDomain(req.Filters)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error(), nil)
		return
	}

	sq.OrgID = orgID
	sq.Filters = filters
	// Bind the authenticated reader (user + role ids) so every arm applies
	// access.DocReadPredicate — spaces AND sensitivity labels; without an
	// identity it fail-closes to commons/open spaces, public/internal only.
	search.BindCaller(r.Context(), sq)
	if req.Mode != "" {
		sq.SearchMode = req.Mode
	}

	candidates, err := h.retriever.Retrieve(r.Context(), sq)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	sources := h.citationSources(r.Context(), orgID, candidates)
	response.JSON(w, http.StatusOK, h.candidateDTOs(r.Context(), candidates, sources), nil)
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

	// Close the learning loop (P4.3/P4.4): the rating reinforces or demotes
	// the answer's memory; a correction becomes durable knowledge that the
	// orchestrator surfaces on the next related question. Non-fatal — the
	// recorded rating above is the source of truth.
	if h.learning != nil {
		if lerr := h.learning.ProcessAnswerFeedback(r.Context(), orgID, req.HistoryID, req.Rating, req.Correction, userIDFromRequest(r)); lerr != nil {
			// The recorded rating above is the source of truth, but a dead
			// learning path must be LOUD — a rating that silently teaches
			// nothing is the exact failure this feature exists to prevent.
			slog.Warn("learning loop failed for feedback",
				"history_id", req.HistoryID, "rating", req.Rating, "error", lerr)
		}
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

// ListConversations handles GET /search/conversations — the chat-history
// sidebar's list, scoped to the caller's own threads (never another org
// member's, even within the same org).
func (h *SearchHandler) ListConversations(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	_, userID := mustParseOrg(orgID, r)

	limit := 50
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 {
		limit = v
	}

	list, err := h.repo.ListConversations(r.Context(), orgID, userID.String(), limit)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	if list == nil {
		list = []*domain.Conversation{}
	}
	response.JSON(w, http.StatusOK, list, nil)
}

// GetConversation handles GET /search/conversations/{id} — one thread's full
// turn-by-turn history, so the assistant page can hydrate a past conversation
// exactly as it was asked.
func (h *SearchHandler) GetConversation(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	_, userID := mustParseOrg(orgID, r)
	conversationID := chi.URLParam(r, "id")

	entries, err := h.repo.GetConversation(r.Context(), orgID, userID.String(), conversationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	if entries == nil {
		entries = []*domain.SearchHistoryEntry{}
	}
	h.attachCitations(r.Context(), entries)
	response.JSON(w, http.StatusOK, entries, nil)
}

// attachCitations fills each turn's Citations from the document ids that were
// persisted with it. A reopened conversation therefore shows what the answer
// was grounded in, not just what it said — the ids were always stored, nothing
// rendered them.
func (h *SearchHandler) attachCitations(ctx context.Context, entries []*domain.SearchHistoryEntry) {
	if h.titles == nil {
		return
	}
	var ids []string
	for _, e := range entries {
		ids = append(ids, e.RetrievedDocs...)
	}
	if len(ids) == 0 {
		return
	}
	// One lookup for the whole thread: a conversation's turns usually cite
	// overlapping items, and titles must not cost a query per turn.
	titles, err := h.titles.TitlesByIDs(ctx, access.FromContext(ctx), ids)
	if err != nil {
		// Degrade to id-only citations: the link still works, the label is
		// missing. Failing the whole conversation over a title is worse.
		slog.Warn("conversation citation titles unavailable", "error", err)
		titles = map[string]string{}
	}
	for _, e := range entries {
		if len(e.RetrievedDocs) == 0 {
			continue
		}
		cites := make([]domain.DocCitation, 0, len(e.RetrievedDocs))
		for _, id := range e.RetrievedDocs {
			cites = append(cites, domain.DocCitation{
				DocumentID: id,
				Title:      titles[id],
				URL:        itemURL(id),
			})
		}
		e.Citations = cites
	}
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
