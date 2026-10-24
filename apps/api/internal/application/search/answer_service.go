package search

import (
	"company-brain/api/internal/contextengine"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"company-brain/api/internal/ai/llmrouter"
	"company-brain/api/internal/ai/providers"
	"company-brain/api/internal/domain/search"
	domainTrust "company-brain/api/internal/domain/trust"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/observability/metrics"
	"company-brain/api/internal/observability/tracing"
	appTrust "company-brain/api/internal/trust"
	"company-brain/api/internal/websearch"
	"github.com/google/uuid"
)

// sanitizeGeneration strips formatting debris some models wrap around an
// answer: markdown code fences and leaked "thought"/"text" preamble lines
// (observed live with gemini-flash through the OpenAI-compat endpoint —
// answers arrived as "```text\nthought\n<the actual answer>").
// answerMaxTokens is the limit for one generated answer. A cited answer of a few short paragraphs, with a
// [Chunk ID: ...] marker per claim, runs past 512 tokens, and the answer used to stop mid-sentence (once
// inside a citation marker). The model's hidden thinking also counts against this limit, so it is generous.
const answerMaxTokens = 2048

func sanitizeGeneration(content string) string {
	s := strings.TrimSpace(content)
	if strings.HasPrefix(s, "```") {
		if nl := strings.Index(s, "\n"); nl != -1 {
			s = s[nl+1:]
		} else {
			s = strings.TrimPrefix(s, "```")
		}
	}
	s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	for {
		trimmed := strings.TrimSpace(s)
		nl := strings.Index(trimmed, "\n")
		first := trimmed
		if nl != -1 {
			first = trimmed[:nl]
		}
		switch strings.ToLower(strings.TrimSpace(first)) {
		case "thought", "thoughts", "text":
			if nl == -1 {
				return ""
			}
			s = trimmed[nl+1:]
			continue
		}
		return trimmed
	}
}

// jsonPayload marshals a trace payload; %v-formatted slices are not JSON
// (["A" "B"] vs ["A","B"]) and silently fail the reasoning_trace insert on
// every entity-bearing question — found by the P8 load ladder.
func jsonPayload(v map[string]interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// auditWrite records the outcome of a compliance-relevant write (trust
// trace, provenance, history, trust score). Previously these were fired
// with `_ =`, so a failed audit/trust record vanished silently — a
// tamper-evidence gap. Now every failure is logged and counted on the
// company_brain_audit_write_failures_total metric so it can alert.
func auditWrite(record, historyID string, err error) {
	if err != nil {
		metrics.CountAuditWriteFailure(record)
		slog.Default().Error("audit/trust write failed",
			slog.String("record", record),
			slog.String("history_id", historyID),
			slog.Any("error", err))
	}
}

// Meter records per-org usage for billing (H5.4). Kept as a narrow interface
// so the search package takes no dependency on the metering package.
type Meter interface {
	Record(ctx context.Context, orgID, metric string, quantity int64)
}

// Billing charges the coin wallet for a delivered answer (ADR-014: 1 coin).
// Narrow interface (satisfied structurally by *billing.Service) so this
// package takes no dependency on billing. orgID is a string here to match
// this package's own convention; parsed to uuid.UUID at each call site.
type Billing interface {
	Debit(ctx context.Context, orgID uuid.UUID, coins int64, idempotencyKey, reason string) error
}

// answerCoins is ADR-014's flat per-answer price ("An answer (Ask), briefing
// or document summary — 1 coin, plus model cost above a threshold"). The
// "plus model cost above a threshold" half isn't implemented yet — no
// threshold has been set — so this is the flat floor only, same caveat as
// the rest of the rate card ("to be tuned with real cost data").
const answerCoins = 1

// chargeForAnswer debits the flat per-answer price, best-effort — a
// delivered answer is never un-delivered over a billing hiccup. Shared by
// both answer-generation paths (the full pipeline and conversationalReply),
// keyed by historyID so each is charged exactly once even if called twice
// for the same entry.
func (s *AnswerService) chargeForAnswer(ctx context.Context, orgID, historyID string) {
	if s.billing == nil {
		return
	}
	orgUUID, err := uuid.Parse(orgID)
	if err != nil {
		return
	}
	if err := s.billing.Debit(ctx, orgUUID, answerCoins, "answer_"+historyID, "answer delivered"); err != nil {
		slog.Warn("search: failed to charge for an answer", "history_id", historyID, "error", err)
	}
}

// CatalogProvider supplies a bounded listing of the org's saved items (titles
// + one-line summaries) as a context section. It makes collection-level
// questions ("what's in my library?", "do I have anything about X?")
// answerable — chunk retrieval can't see the shape of the library, only its
// contents. Narrow interface for the same reason as Meter.
type CatalogProvider interface {
	CatalogSection(ctx context.Context, orgID string) (section string, itemCount int)
}

// catalogBudgetTokens bounds the catalog's share of the context window,
// alongside memoryBudgetTokens/graphBudgetTokens (context_orchestrator.go).
const catalogBudgetTokens = 500

// WebSearchProvider supplies live public-web results for a question.
// Optional — a nil provider makes the "web"/"both" retrieval-source modes
// degrade to knowledge-only, the same nil-safe shape as CatalogProvider and
// the context orchestrator.
type WebSearchProvider interface {
	Search(ctx context.Context, query string) ([]websearch.Result, error)
}

// webBudgetTokens bounds the web section's share of the context window,
// alongside memoryBudgetTokens/graphBudgetTokens/catalogBudgetTokens.
const webBudgetTokens = 700

// webResultMaxResults / webSnippetMaxLength bound the web section to a
// handful of trimmed snippets, not full pages, keeping it inside its budget.
const webResultMaxResults = 5
const webSnippetMaxLength = 400

type AnswerService struct {
	analyzer     *QueryAnalyzer
	retriever    *HybridRetriever
	ranker       *RankingService
	contextBuild *ContextBuilder
	promptBuild  *PromptBuilder
	aiProvider   providers.ModelProvider
	repo         search.SearchRepository
	analytics    *AnalyticsService
	trustEngine  *appTrust.TrustEngine
	telemetry    *appTrust.TelemetryCollector
	meter        Meter
	billing      Billing
	orchestrator *ContextOrchestrator // optional — P3 context orchestration (flag-gated)
	critic       *CriticService       // optional — P4.1 verifier loop (flag-gated)
	catalog      CatalogProvider      // optional — PE library-catalog context
	webSearch    WebSearchProvider    // optional — Phase 2 web-augmented retrieval
	resolver     *llmrouter.Resolver  // optional — PE audit item 8: per-org model selection
}

// SetCatalog wires the library-catalog context source.
func (s *AnswerService) SetCatalog(c CatalogProvider) { s.catalog = c }

// SetWebSearch wires the optional web-search retrieval leg (Phase 2). Nil by
// default — the "web"/"both" source modes degrade to knowledge-only until a
// provider (e.g. tavily.Client) is configured.
func (s *AnswerService) SetWebSearch(p WebSearchProvider) { s.webSearch = p }

// SetCritic wires the pre-delivery verifier loop (P4.1, critic_loop flag).
func (s *AnswerService) SetCritic(c *CriticService) { s.critic = c }

// SetContextOrchestrator wires memory-aware context assembly (P3.1). The
// orchestrator is flag-gated per org (context_orchestrator), so setting it
// changes nothing until the flag is enabled — that separation is the G3 A/B.
func (s *AnswerService) SetContextOrchestrator(o *ContextOrchestrator) { s.orchestrator = o }

// SetMeter enables usage metering on the answer path.
func (s *AnswerService) SetMeter(m Meter) { s.meter = m }

// SetBilling enables coin charging on the answer path — safe to never call
// (billing stays off, same as every other optional integration).
func (s *AnswerService) SetBilling(b Billing) { s.billing = b }

// SetResolver enables per-org model selection (PE audit item 8): when an org
// has picked a default provider in Settings, chat generation uses it instead
// of the platform-wide default — the same llmrouter.Resolver the Agent
// Runtime agents already use, reused rather than duplicated. Unset, every
// call falls back to the fixed aiProvider exactly as before this existed.
func (s *AnswerService) SetResolver(r *llmrouter.Resolver) { s.resolver = r }

// provider resolves which ModelProvider a single call should use: the org's
// configured default when a resolver is wired and the org has one, otherwise
// the fixed platform default. "chat" is the agentName passed to the
// resolver — chat has no per-agent binding today, so this always falls
// through to the org's default-provider row (or the platform fallback).
func (s *AnswerService) provider(ctx context.Context, orgID string) providers.ModelProvider {
	if s.resolver == nil || orgID == "" {
		return s.aiProvider
	}
	orgUUID, err := uuid.Parse(orgID)
	if err != nil {
		return s.aiProvider
	}
	return s.resolver.For(ctx, orgUUID, "chat")
}

func NewAnswerService(
	analyzer *QueryAnalyzer,
	retriever *HybridRetriever,
	ranker *RankingService,
	contextBuild *ContextBuilder,
	promptBuild *PromptBuilder,
	aiProvider providers.ModelProvider,
	repo search.SearchRepository,
	analytics *AnalyticsService,
	trustEngine *appTrust.TrustEngine,
	telemetry *appTrust.TelemetryCollector,
) *AnswerService {
	return &AnswerService{
		analyzer:     analyzer,
		retriever:    retriever,
		ranker:       ranker,
		contextBuild: contextBuild,
		promptBuild:  promptBuild,
		aiProvider:   aiProvider,
		repo:         repo,
		analytics:    analytics,
		trustEngine:  trustEngine,
		telemetry:    telemetry,
	}
}

// sources selects which retrieval legs run: "" / "knowledge" (default) is the
// existing document-grounded behavior; "web" answers from live web search
// only; "both" combines them. Unrecognized values fall back to "knowledge" —
// permissive, like the existing mode parameter.
func (s *AnswerService) Ask(ctx context.Context, orgID string, question string, mode string, sources string, documentID string, filters *search.Filters, userID string, conversationID string) (*search.SearchHistoryEntry, []*search.RetrievalCandidate, error) {
	return s.askPipeline(ctx, orgID, question, mode, sources, documentID, filters, nil, userID, conversationID)
}

// AskStream runs the identical RAG pipeline but delivers generation text
// incrementally through onChunk as the model produces it. The trust gate is
// unchanged: the grounding audit runs on the full answer after generation,
// and the returned history entry — the final answer with any hallucination
// warning and the real confidence — is only available once the audit
// completes. Streaming changes delivery, not trust.
func (s *AnswerService) AskStream(ctx context.Context, orgID string, question string, mode string, sources string, documentID string, filters *search.Filters, onChunk func(text string), userID string, conversationID string) (*search.SearchHistoryEntry, []*search.RetrievalCandidate, error) {
	return s.askPipeline(ctx, orgID, question, mode, sources, documentID, filters, onChunk, userID, conversationID)
}

// webSearchSection runs the optional web-search provider and formats a
// bounded context section from its results. Errors degrade to no section —
// the same non-fatal shape as every other optional context source (catalog,
// memory, graph): a flaky search API must never sink the whole answer.
func (s *AnswerService) webSearchSection(ctx context.Context, question string) (string, int) {
	if s.webSearch == nil {
		return "", 0
	}
	results, err := s.webSearch.Search(ctx, question)
	if err != nil {
		slog.Default().Warn("web search degraded", slog.Any("error", err))
		return "", 0
	}
	if len(results) > webResultMaxResults {
		results = results[:webResultMaxResults]
	}
	if len(results) == 0 {
		return "", 0
	}

	var b strings.Builder
	for i, r := range results {
		snippet := strings.TrimSpace(r.Snippet)
		if len(snippet) > webSnippetMaxLength {
			snippet = snippet[:webSnippetMaxLength] + "…"
		}
		fmt.Fprintf(&b, "%d. %s — %s (%s)\n", i+1, r.Title, snippet, r.URL)
	}

	section := fmt.Sprintf(
		"WEB SEARCH RESULTS — live results from the public web, not organizational knowledge. Attribute any claim drawn from these to its source and note that it comes from the web, not this library.\n%s",
		b.String())
	return section, len(results)
}

func (s *AnswerService) askPipeline(ctx context.Context, orgID string, question string, mode string, sources string, documentID string, filters *search.Filters, onChunk func(text string), userID string, conversationID string) (*search.SearchHistoryEntry, []*search.RetrievalCandidate, error) {
	// "web" alone skips document-grounded retrieval entirely (no catalog,
	// memory, graph, or chunk search) — an explicit ask for live-web-only
	// answers must not get org knowledge mixed back in.
	useWeb := sources == "web" || sources == "both"
	useKnowledge := sources != "web"
	startTime := time.Now()
	historyID := uuid.New().String()
	provider := s.provider(ctx, orgID)

	ctx, rootSpan := tracing.Start(ctx, "rag.ask")
	defer rootSpan.End()

	s.telemetry.StartTrace(ctx, historyID, provider.Name())
	defer func() {
		s.telemetry.RecordLatency(historyID, "overall", startTime)
	}()

	// 1. Analyze query
	stageStart := time.Now()
	analyzeCtx, analyzeSpan := tracing.Start(ctx, "rag.analyze")
	sq, err := s.analyzer.Analyze(analyzeCtx, question)
	analyzeSpan.End()
	metrics.ObserveRAGStage("analyze", time.Since(stageStart))
	if err != nil {
		metrics.CountRAGQuery("error")
		return nil, nil, err
	}
	sq.OrgID = orgID
	// The reader comes from the authenticated context (or a caller pinned by
	// a non-HTTP entry point such as MCP), never the payload. It is pinned on
	// ctx so every seam — retrieval arms, catalog, memory recall, graph
	// identities, the citation gate — applies the same access.DocReadPredicate.
	// Absent an identity, everything fails closed to commons/open spaces and
	// public/internal knowledge.
	caller := access.FromContext(ctx)
	caller.OrgID = orgID
	ctx = access.WithCaller(ctx, caller)
	BindCaller(ctx, sq)
	if mode != "" {
		sq.SearchMode = mode
	}
	if documentID != "" {
		sq.Metadata["document_id"] = documentID
	}
	// The caller's filters ride on the structured query, so every arm narrows
	// before its LIMIT — an answer grounded in "the 15 best passages overall,
	// minus the ones the filter excluded" is a worse answer than one grounded
	// in the 15 best passages inside the slice the person asked about.
	sq.Filters = filters

	// Small-talk / platform-meta questions are decided before retrieval runs
	// at all, not after. Routing this off the post-retrieval evidence
	// threshold (as before) meant a short casual question like "how are you
	// doing today" could coincidentally score above the semantic-similarity
	// bar against an unrelated document and get routed into the grounded
	// citation path — producing a nonsensical "failed trust grounding"
	// warning banner over an answer that was never trying to cite anything.
	// isConversational's false-positive cost (a friendly reply with no
	// citations instead of a possible grounded one) is unchanged by moving
	// the check earlier; this only removes the false-negative risk above.
	// Gated on !useWeb: some conversational phrases ("search the web for…")
	// are themselves substrings of a genuine explicit web-search request —
	// when the caller asked for sources=web/both, let the normal retrieval
	// pipeline run so that request still actually searches the web instead
	// of being swallowed by the small-talk shortcut.
	if !useWeb && isConversational(question) {
		return s.conversationalReply(ctx, orgID, question, historyID, sq.SearchMode, startTime, onChunk, useWeb, userID, conversationID)
	}

	auditWrite("reasoning_trace", historyID, s.trustEngine.RecordReasoningTrace(ctx, &domainTrust.ReasoningTrace{
		HistoryID:        historyID,
		StepName:         "Query Analysis",
		StepDescription:  fmt.Sprintf("Analyzed user query. Detected search mode: %s", sq.SearchMode),
		InputPayload:     fmt.Sprintf(`{"question": %q}`, question),
		OutputPayload:    jsonPayload(map[string]interface{}{"search_mode": sq.SearchMode, "entities": sq.Entities}),
		ConfidenceBounds: 0.95,
	}))

	// 2. Retrieve candidates
	var candidates []*search.RetrievalCandidate
	if useKnowledge {
		stageStart = time.Now()
		retrieveCtx, retrieveSpan := tracing.Start(ctx, "rag.retrieve")
		candidates, err = s.retriever.Retrieve(retrieveCtx, sq)
		retrieveSpan.End()
		metrics.ObserveRAGStage("retrieve", time.Since(stageStart))
		if err != nil {
			metrics.CountRAGQuery("error")
			return nil, nil, err
		}
		s.telemetry.RecordLatency(historyID, "retrieval", stageStart)

		auditWrite("reasoning_trace", historyID, s.trustEngine.RecordReasoningTrace(ctx, &domainTrust.ReasoningTrace{
			HistoryID:        historyID,
			StepName:         "Hybrid Retrieval",
			StepDescription:  fmt.Sprintf("Retrieved %d candidates from semantic, keyword, and graph indexes", len(candidates)),
			InputPayload:     jsonPayload(map[string]interface{}{"entities": sq.Entities}),
			OutputPayload:    fmt.Sprintf(`{"candidate_count": %d}`, len(candidates)),
			ConfidenceBounds: 0.90,
		}))
	}

	// 3. Rank candidates
	var ranked []*search.RetrievalCandidate
	if useKnowledge {
		stageStart = time.Now()
		rankCtx, rankSpan := tracing.Start(ctx, "rag.rank")
		ranked, err = s.ranker.Rank(rankCtx, orgID, candidates)
		rankSpan.End()
		metrics.ObserveRAGStage("rank", time.Since(stageStart))
		if err != nil {
			metrics.CountRAGQuery("error")
			return nil, nil, err
		}
		s.telemetry.RecordLatency(historyID, "graph", stageStart)

		auditWrite("reasoning_trace", historyID, s.trustEngine.RecordReasoningTrace(ctx, &domainTrust.ReasoningTrace{
			HistoryID:        historyID,
			StepName:         "Ranking Candidates",
			StepDescription:  fmt.Sprintf("Ranked and filtered candidates to top %d", len(ranked)),
			InputPayload:     `{}`,
			OutputPayload:    fmt.Sprintf(`{"ranked_count": %d}`, len(ranked)),
			ConfidenceBounds: 0.85,
		}))
	}

	// 3.5. Orchestrated context sources (P3.1). Assembled BEFORE the
	// evidence threshold: organizational memory is provenance-carrying
	// knowledge, and a question answerable purely from memory ("what did I
	// ask you earlier?") must not be refused just because document evidence
	// is thin — the first G3 A/B showed the gate structurally blocked the
	// orchestrator's primary use case.
	memorySection := ""
	memoryCount := 0
	var packet *contextengine.Packet
	graphSection := ""
	graphCount := 0
	catalogSection := ""
	catalogCount := 0
	if useKnowledge {
		if s.orchestrator.Enabled(ctx, orgID) {
			memorySection, memoryCount, packet = s.orchestrator.ContextPacket(ctx, orgID, question)
			graphSection, graphCount = s.orchestrator.GraphSection(ctx, orgID, question)
		}

		// Library catalog (PE): only for org-wide asks — a chat scoped to one
		// document doesn't need (or want) the whole library listed beside it.
		if s.catalog != nil && documentID == "" {
			catalogSection, catalogCount = s.catalog.CatalogSection(ctx, orgID)
		}
	}

	// Live web search (Phase 2): independent of useKnowledge — "web" and
	// "both" both want it, "knowledge" (default) never calls it.
	webSection := ""
	webCount := 0
	if useWeb {
		webSection, webCount = s.webSearchSection(ctx, question)
		if webSection != "" {
			auditWrite("reasoning_trace", historyID, s.trustEngine.RecordReasoningTrace(ctx, &domainTrust.ReasoningTrace{
				HistoryID:        historyID,
				StepName:         "Web Search",
				StepDescription:  fmt.Sprintf("Retrieved %d results from the public web", webCount),
				InputPayload:     fmt.Sprintf(`{"question": %q}`, question),
				OutputPayload:    fmt.Sprintf(`{"results": %d}`, webCount),
				ConfidenceBounds: 0.70,
			}))
		}
	}

	// 4. Evidence-First retrieval threshold validation
	var bestScore float64
	for _, c := range ranked {
		if c.FinalScore > bestScore {
			bestScore = c.FinalScore
		}
	}

	// Recalled memory counts toward answerability with a conservative score:
	// grounded in prior evidence-backed answers, but one step removed from
	// primary documents.
	candidateCount := len(ranked)
	if memoryCount > 0 {
		candidateCount++
		if bestScore < MemoryEvidenceScore {
			bestScore = MemoryEvidenceScore
		}
	}
	// A non-empty library makes collection-level questions answerable even
	// when no chunk matches — the catalog IS the evidence for those.
	if catalogCount > 0 {
		candidateCount++
		if bestScore < CatalogEvidenceScore {
			bestScore = CatalogEvidenceScore
		}
	}
	// Web results count as external, lower-trust evidence — enough to answer
	// a "web"/"both" ask that has no document match at all, but never
	// outranking real organizational evidence or memory.
	if webCount > 0 {
		candidateCount++
		if bestScore < WebEvidenceScore {
			bestScore = WebEvidenceScore
		}
	}

	// Evidence-first guard (shared with the eval harness, H3.2): when the best
	// candidate is too weak to ground an answer, never return a blunt
	// "insufficient information" refusal. Breno always attempts to help —
	// small-talk/platform questions get their existing warm reply, and a
	// genuine organizational question with nothing found is answered from
	// general knowledge, plainly disclosed as not drawn from the user's own
	// records (see conversationalReply and its prompt for the exact framing,
	// including the "say so if uncertain" and "don't invent live data" rules).
	if !s.ranker.Fusion().MeetsEvidenceThreshold(bestScore, candidateCount) {
		return s.conversationalReply(ctx, orgID, question, historyID, sq.SearchMode, startTime, onChunk, useWeb, userID, conversationID)
	}

	// 5. Build Context under one explicit token budget (P3.1). When the
	// orchestrator is enabled for the org, a bounded organizational-memory
	// section joins the evidence; the evidence budget shrinks accordingly so
	// the total window is unchanged (clean A/B against the flag-off path).
	stageStart = time.Now()
	buildCtx, buildSpan := tracing.Start(ctx, "rag.context")
	evidenceBudget := totalContextTokens
	if memorySection != "" {
		evidenceBudget -= memoryBudgetTokens
	}
	if graphSection != "" {
		evidenceBudget -= graphBudgetTokens
	}
	if catalogSection != "" {
		evidenceBudget -= catalogBudgetTokens
	}
	if webSection != "" {
		evidenceBudget -= webBudgetTokens
	}
	contextText, includedChunks, err := s.contextBuild.BuildContext(buildCtx, orgID, ranked, evidenceBudget)
	buildSpan.End()
	metrics.ObserveRAGStage("context", time.Since(stageStart))
	if err != nil {
		metrics.CountRAGQuery("error")
		return nil, nil, err
	}
	if webSection != "" {
		contextText = webSection + "\n\n" + contextText
	}
	if catalogSection != "" {
		contextText = catalogSection + "\n\n" + contextText
	}
	if graphSection != "" {
		contextText = graphSection + "\n\n" + contextText
	}
	if memorySection != "" {
		contextText = memorySection + "\n\n" + contextText
		auditWrite("reasoning_trace", historyID, s.trustEngine.RecordReasoningTrace(ctx, &domainTrust.ReasoningTrace{
			HistoryID:        historyID,
			StepName:         "Memory Recall",
			StepDescription:  fmt.Sprintf("Context orchestrator recalled %d organizational memories into the context window", memoryCount),
			InputPayload:     fmt.Sprintf(`{"question": %q}`, question),
			OutputPayload:    fmt.Sprintf(`{"memories": %d, "graph_entities": %d, "memory_budget_tokens": %d, "graph_budget_tokens": %d}`, memoryCount, graphCount, memoryBudgetTokens, graphBudgetTokens),
			ConfidenceBounds: 0.80,
		}))
	}

	// 6. Generate answer using AI model provider
	systemPrompt := s.promptBuild.BuildSystemPrompt()
	userPrompt := s.promptBuild.BuildAnswerPrompt(question, contextText)

	aiReq := providers.GenerateRequest{
		SystemPrompt: systemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    answerMaxTokens,
		Temperature:  0.2, // Low temperature for high factual reasoning grounding
	}

	stageStart = time.Now()
	genCtx, genSpan := tracing.Start(ctx, "rag.generate")
	var aiResp providers.GenerateResponse
	if onChunk == nil {
		aiResp, err = provider.Generate(genCtx, aiReq)
	} else {
		// Streaming delivery: forward text increments to the caller while
		// the full response assembles; providers without native streaming
		// fall back to a single chunk.
		var stream <-chan providers.StreamChunk
		stream, err = providers.GenerateStreamOrFallback(genCtx, provider, aiReq)
		if err == nil {
			for chunk := range stream {
				if chunk.Done {
					err = chunk.Err
					aiResp = chunk.Response
					break
				}
				if chunk.Text != "" {
					onChunk(chunk.Text)
				}
			}
		}
	}
	genSpan.End()
	metrics.ObserveRAGStage("generate", time.Since(stageStart))
	if err != nil {
		metrics.CountRAGQuery("error")
		return nil, nil, err
	}
	aiResp.Content = sanitizeGeneration(aiResp.Content)
	s.telemetry.RecordLatency(historyID, "reasoning", stageStart)
	s.telemetry.RecordTokens(historyID, aiResp.PromptTokens, aiResp.OutputTokens)

	auditWrite("reasoning_trace", historyID, s.trustEngine.RecordReasoningTrace(ctx, &domainTrust.ReasoningTrace{
		HistoryID:        historyID,
		StepName:         "LLM Answer Generation",
		StepDescription:  "Generated draft response using LLM provider",
		InputPayload:     `{}`,
		OutputPayload:    fmt.Sprintf(`{"tokens": %d}`, aiResp.TotalTokens),
		ConfidenceBounds: bestScore,
	}))

	// 6.5. Critic/Verifier loop (P4.1, flag-gated): a second model pass
	// checks the draft against the exact context the generator saw. A failed
	// verdict triggers ONE guided regeneration with the critique injected.
	// Non-streaming only — streamed text has already reached the client and
	// cannot be unsaid; the post-hoc grounding audit still covers that path.
	if onChunk == nil && s.critic.Enabled(ctx, orgID) {
		fullContext := contextText
		verdict := s.critic.Verify(ctx, question, fullContext, aiResp.Content)
		auditWrite("reasoning_trace", historyID, s.trustEngine.RecordReasoningTrace(ctx, &domainTrust.ReasoningTrace{
			HistoryID:        historyID,
			StepName:         "Critic Verification",
			StepDescription:  "Verifier model checked the draft answer against its context before delivery",
			InputPayload:     `{}`,
			OutputPayload:    fmt.Sprintf(`{"pass": %t, "critique": %q}`, verdict.Pass, verdict.Critique),
			ConfidenceBounds: 0.85,
		}))
		if !verdict.Pass && strings.TrimSpace(verdict.Critique) != "" {
			regenStart := time.Now()
			regenResp, regenErr := provider.Generate(ctx, providers.GenerateRequest{
				SystemPrompt: systemPrompt,
				UserPrompt:   s.critic.RegenerationPrompt(question, fullContext, verdict.Critique),
				MaxTokens:    answerMaxTokens,
				Temperature:  0.2,
			})
			if regenErr == nil && strings.TrimSpace(regenResp.Content) != "" {
				aiResp.Content = regenResp.Content
				aiResp.TotalTokens += regenResp.TotalTokens
				aiResp.OutputTokens += regenResp.OutputTokens
				auditWrite("reasoning_trace", historyID, s.trustEngine.RecordReasoningTrace(ctx, &domainTrust.ReasoningTrace{
					HistoryID:        historyID,
					StepName:         "Critic Regeneration",
					StepDescription:  "Draft failed verification; answer regenerated under the critic's constraints",
					InputPayload:     fmt.Sprintf(`{"critique": %q}`, verdict.Critique),
					OutputPayload:    fmt.Sprintf(`{"regen_ms": %d, "tokens": %d}`, time.Since(regenStart).Milliseconds(), regenResp.TotalTokens),
					ConfidenceBounds: 0.85,
				}))
				metrics.CountRAGQuery("critic_regenerated")
			}
		}
	}

	// 7. Trust Layer: Audit Grounding & Provenance.
	// The auditor must see the SAME context the generator saw: memory and
	// graph sections are provenance-carrying organizational knowledge, and
	// without them here every orchestrator-informed statement scores as a
	// hallucination (observed in the first G3 A/B — pair confidence crashed
	// 0.472→0.100 when memory fed the answer). The API's evidence array is
	// unchanged; these synthetic candidates exist for the audit only.
	// The synthetic sections go FIRST: the auditor's prompt only includes the
	// first ~12 chunks, so a section appended after a full evidence list falls
	// outside its window and every statement it fed scores as a hallucination
	// (observed live: catalog-grounded answers shipped wearing a false
	// warning banner).
	var auditChunks []*search.RetrievalCandidate
	if memorySection != "" {
		auditChunks = append(auditChunks, &search.RetrievalCandidate{
			ChunkID: "memory:" + historyID, DocumentID: "memory",
			Text: memorySection, Method: "MEMORY", ConfidenceScore: 0.8, FinalScore: 0.8,
		})
	}
	if graphSection != "" {
		auditChunks = append(auditChunks, &search.RetrievalCandidate{
			ChunkID: "graph:" + historyID, DocumentID: "graph",
			Text: graphSection, Method: "GRAPH", ConfidenceScore: 0.9, FinalScore: 0.9,
		})
	}
	if catalogSection != "" {
		auditChunks = append(auditChunks, &search.RetrievalCandidate{
			ChunkID: "catalog:" + historyID, DocumentID: "catalog",
			Text: catalogSection, Method: "CATALOG", ConfidenceScore: 0.9, FinalScore: 0.9,
		})
	}
	if webSection != "" {
		auditChunks = append(auditChunks, &search.RetrievalCandidate{
			ChunkID: "web:" + historyID, DocumentID: "web",
			Text: webSection, Method: "WEB", ConfidenceScore: 0.6, FinalScore: 0.6,
		})
	}
	auditChunks = append(auditChunks, includedChunks...)
	tAudit := time.Now()
	audit, errAudit := s.trustEngine.AuditGrounding(ctx, historyID, aiResp.Content, auditChunks)
	if errAudit == nil {
		auditWrite("search_provenance", historyID, s.trustEngine.RecordSearchProvenance(ctx, historyID, includedChunks, aiResp.Content))
	}
	s.telemetry.RecordLatency(historyID, "connector", tAudit)

	auditWrite("reasoning_trace", historyID, s.trustEngine.RecordReasoningTrace(ctx, &domainTrust.ReasoningTrace{
		HistoryID:        historyID,
		StepName:         "Grounding Audit",
		StepDescription:  fmt.Sprintf("Evaluated response grounding score: %.2f", audit.Score),
		InputPayload:     `{}`,
		OutputPayload:    fmt.Sprintf(`{"grounding_score": %.2f, "statements": %d}`, audit.Score, len(audit.Statements)),
		ConfidenceBounds: audit.Score,
	}))

	answerContent := stripUnknownCitations(aiResp.Content, includedChunks)
	overallConfidence := bestScore * audit.Score
	if audit.Score < 0.6 {
		if disclosesGeneralKnowledge(answerContent) {
			// The model already told the user it's stepping outside their
			// saved knowledge for this part of the answer — a low grounding
			// score here is the expected result of an honest disclosure, not
			// a hallucination risk, so it must not wear the scary banner
			// (that false positive was the other half of "almost every
			// question reads as a refusal").
			overallConfidence = 0.3
		} else {
			answerContent = "Warning: The generated answer failed platform trust grounding standards and might contain hallucinated info.\n\n" + answerContent
			overallConfidence = 0.1
		}
	}

	if strings.Contains(strings.ToLower(answerContent), "insufficient information") {
		overallConfidence = 0.0
	}

	// Update trust score for this action/history entry
	auditWrite("trust_score", historyID, s.trustEngine.SaveTrustScore(ctx, &domainTrust.TrustScore{
		EntityID:            historyID,
		EntityType:          "search_history",
		SemanticConfidence:  bestScore,
		RetrievalConfidence: bestScore,
		GroundingScore:      audit.Score,
		FreshnessScore:      0.9,
		AuthorityScore:      0.9,
		ConsensusScore:      0.9,
		ReasoningConfidence: 0.9,
		OverallTrust:        overallConfidence,
		LastSeen:            time.Now(),
		LastModified:        time.Now(),
	}))

	retrievedDocs := make(map[string]bool)
	retrievedEntities := make(map[string]bool)

	for _, c := range includedChunks {
		retrievedDocs[c.DocumentID] = true
	}
	for _, ent := range sq.Entities {
		retrievedEntities[ent] = true
	}

	docList := []string{}
	for id := range retrievedDocs {
		// Memory/graph synthetic candidates carry no document id; an empty
		// string fails the uuid[] cast and loses the whole history row.
		if id != "" {
			docList = append(docList, id)
		}
	}
	// Sorted so the stored citations read in the same order every time; a map
	// range would reshuffle a reopened conversation's citations between loads.
	sort.Strings(docList)
	entList := []string{}
	for id := range retrievedEntities {
		entList = append(entList, id)
	}

	entry := &search.SearchHistoryEntry{
		ID:                   historyID,
		OrgID:                orgID,
		UserID:               userID,
		ConversationID:       conversationID,
		Question:             question,
		Answer:               answerContent,
		Confidence:           overallConfidence,
		SearchMode:           sq.SearchMode,
		PromptVersion:        s.promptBuild.Version(),
		ModelVersion:         provider.Name(),
		RetrievalVersion:     "v1.0",
		ProcessingTimeMs:     int(time.Since(startTime).Milliseconds()),
		RetrievedChunkCount:  len(includedChunks),
		RetrievedEntityCount: len(entList),
		RetrievedDocs:        docList,
		RetrievedEntities:    entList,
		Feedback:             "",
		TokensUsed:           aiResp.TotalTokens,
	}
	// Visible provenance: the remembered facts and decisions the answer used,
	// with when each was true (docs 06 §6).
	if packet != nil && !packet.Empty() {
		entry.Context, _ = json.Marshal(packet)
	}

	// Record execution metrics in analytics & history DB
	auditWrite("search_history", historyID, s.repo.SaveHistory(ctx, entry))
	s.analytics.LogSearchQuery(ctx, question, time.Since(startTime), len(includedChunks), len(audit.Statements))
	metrics.CountRAGQuery("answered")

	// Meter billable usage (H5.4).
	if s.meter != nil {
		s.meter.Record(ctx, orgID, "rag_query", 1)
		if aiResp.TotalTokens > 0 {
			s.meter.Record(ctx, orgID, "llm_tokens", int64(aiResp.TotalTokens))
		}
	}
	s.chargeForAnswer(ctx, orgID, historyID)

	// Commit telemetry trace
	hallucinationRate := 0.0
	if audit.Score < 1.0 {
		hallucinationRate = 1.0 - audit.Score
	}
	s.telemetry.CommitTrace(ctx, historyID, hallucinationRate)

	// Close the observe loop (P3.1): remember this interaction in working
	// memory so subsequent related questions can recall it. Non-fatal.
	if s.orchestrator.Enabled(ctx, orgID) {
		if err := s.orchestrator.ObserveInteraction(ctx, orgID, historyID, question, entry.Answer, entry.Confidence, entry.RetrievedDocs); err != nil {
			// The answer already succeeded — memory write failure must not fail it.
			metrics.CountRAGQuery("memory_observe_failed")
		}
	}

	return entry, includedChunks, nil
}

// conversationalReply answers everything that reaches it without retrieval
// evidence strong enough to ground a citation-backed answer — small talk,
// platform questions, and genuine organizational questions that came up
// empty alike. No context, no citation requirement, and critically no
// grounding audit: that audit checks generated claims against retrieved
// chunks, which is meaningless (and would wrongly fail) for a reply that was
// never grounded in the first place. Confidence is fixed at a plain "this
// isn't a knowledge-base answer" 0.5 rather than 0.0, so the frontend's
// insufficient-evidence nudge (which only fires on the InsufficientEvidence
// flag, never on confidence alone) doesn't mistake a successful chat reply
// for a refusal.
//
// isConversational still matters here: it distinguishes a real question that
// found nothing (InsufficientEvidence true, so the frontend can offer to try
// the web) from pure small talk (no nudge — "hello" doesn't need one).
func (s *AnswerService) conversationalReply(
	ctx context.Context,
	orgID, question, historyID, searchMode string,
	startTime time.Time,
	onChunk func(text string),
	attemptedWeb bool,
	userID, conversationID string,
) (*search.SearchHistoryEntry, []*search.RetrievalCandidate, error) {
	genuineQuestion := !isConversational(question)
	systemPrompt := s.promptBuild.BuildSystemPrompt()
	userPrompt := s.promptBuild.BuildConversationalPrompt(question, attemptedWeb)
	provider := s.provider(ctx, orgID)

	aiReq := providers.GenerateRequest{
		SystemPrompt: systemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    256,
		Temperature:  0.6, // warmer than the grounded path's 0.2 — this is chat, not fact-recall
	}

	var aiResp providers.GenerateResponse
	var err error
	if onChunk == nil {
		aiResp, err = provider.Generate(ctx, aiReq)
	} else {
		var stream <-chan providers.StreamChunk
		stream, err = providers.GenerateStreamOrFallback(ctx, provider, aiReq)
		if err == nil {
			for chunk := range stream {
				if chunk.Done {
					err = chunk.Err
					aiResp = chunk.Response
					break
				}
				if chunk.Text != "" {
					onChunk(chunk.Text)
				}
			}
		}
	}
	if err != nil {
		metrics.CountRAGQuery("error")
		return nil, nil, err
	}
	answerContent := sanitizeGeneration(aiResp.Content)

	entry := &search.SearchHistoryEntry{
		ID:                   historyID,
		OrgID:                orgID,
		UserID:               userID,
		ConversationID:       conversationID,
		Question:             question,
		Answer:               answerContent,
		Confidence:           0.5,
		SearchMode:           searchMode,
		PromptVersion:        s.promptBuild.Version(),
		ModelVersion:         provider.Name(),
		RetrievalVersion:     "v1.0",
		ProcessingTimeMs:     int(time.Since(startTime).Milliseconds()),
		RetrievedChunkCount:  0,
		RetrievedDocs:        []string{},
		RetrievedEntities:    []string{},
		TokensUsed:           aiResp.TotalTokens,
		InsufficientEvidence: genuineQuestion,
	}
	auditWrite("search_history", historyID, s.repo.SaveHistory(ctx, entry))
	if genuineQuestion {
		metrics.CountRAGQuery("insufficient")
	} else {
		metrics.CountRAGQuery("conversational")
	}
	if s.meter != nil {
		s.meter.Record(ctx, orgID, "rag_query", 1)
		if aiResp.TotalTokens > 0 {
			s.meter.Record(ctx, orgID, "llm_tokens", int64(aiResp.TotalTokens))
		}
	}
	s.chargeForAnswer(ctx, orgID, historyID)
	s.telemetry.CommitTrace(ctx, historyID, 0.0)
	return entry, nil, nil
}
