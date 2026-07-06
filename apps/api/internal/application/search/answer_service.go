package search

import (
	"context"
	"regexp"
	"strings"
	"time"

	"company-brain/api/internal/ai/providers"
	"company-brain/api/internal/domain/search"
	"company-brain/api/internal/observability/metrics"
)

type AnswerService struct {
	analyzer     *QueryAnalyzer
	retriever    *HybridRetriever
	ranker       *RankingService
	contextBuild *ContextBuilder
	promptBuild  *PromptBuilder
	aiProvider   providers.ModelProvider
	repo         search.SearchRepository
	analytics    *AnalyticsService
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
	}
}

func (s *AnswerService) Ask(ctx context.Context, orgID string, question string, mode string) (*search.SearchHistoryEntry, []*search.RetrievalCandidate, error) {
	startTime := time.Now()

	// 1. Analyze query
	stageStart := time.Now()
	sq, err := s.analyzer.Analyze(ctx, question)
	metrics.ObserveRAGStage("analyze", time.Since(stageStart))
	if err != nil {
		metrics.CountRAGQuery("error")
		return nil, nil, err
	}
	sq.OrgID = orgID
	if mode != "" {
		sq.SearchMode = mode
	}

	// 2. Retrieve candidates
	stageStart = time.Now()
	candidates, err := s.retriever.Retrieve(ctx, sq)
	metrics.ObserveRAGStage("retrieve", time.Since(stageStart))
	if err != nil {
		metrics.CountRAGQuery("error")
		return nil, nil, err
	}

	// 3. Rank candidates
	stageStart = time.Now()
	ranked, err := s.ranker.Rank(ctx, orgID, candidates)
	metrics.ObserveRAGStage("rank", time.Since(stageStart))
	if err != nil {
		metrics.CountRAGQuery("error")
		return nil, nil, err
	}

	// 4. Evidence-First retrieval threshold validation
	var bestScore float64
	for _, c := range ranked {
		if c.FinalScore > bestScore {
			bestScore = c.FinalScore
		}
	}

	// If no candidate is above 0.35 confidence threshold, fail fast with Insufficient Information
	if len(ranked) == 0 || bestScore < 0.35 {
		entry := &search.SearchHistoryEntry{
			OrgID:                orgID,
			Question:             question,
			Answer:               "Insufficient information to answer your question from organizational records.",
			Confidence:           0.0,
			SearchMode:           sq.SearchMode,
			PromptVersion:        "v1.0",
			ModelVersion:         s.aiProvider.Name(),
			RetrievalVersion:     "v1.0",
			ProcessingTimeMs:     int(time.Since(startTime).Milliseconds()),
			RetrievedChunkCount:  0,
			RetrievedEntityCount: 0,
			RetrievedDocs:        []string{},
			RetrievedEntities:    []string{},
			Feedback:             "",
			TokensUsed:           0,
		}
		_ = s.repo.SaveHistory(ctx, entry)
		metrics.CountRAGQuery("insufficient")
		return entry, nil, nil
	}

	// 5. Build Context (3000 tokens limit)
	stageStart = time.Now()
	contextText, includedChunks, err := s.contextBuild.BuildContext(ctx, orgID, ranked, 3000)
	metrics.ObserveRAGStage("context", time.Since(stageStart))
	if err != nil {
		metrics.CountRAGQuery("error")
		return nil, nil, err
	}

	// 6. Generate answer using AI model provider
	systemPrompt := s.promptBuild.BuildSystemPrompt()
	userPrompt := s.promptBuild.BuildAnswerPrompt(question, contextText)

	aiReq := providers.GenerateRequest{
		SystemPrompt: systemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    512,
		Temperature:  0.2, // Low temperature for high factual reasoning grounding
	}

	stageStart = time.Now()
	aiResp, err := s.aiProvider.Generate(ctx, aiReq)
	metrics.ObserveRAGStage("generate", time.Since(stageStart))
	if err != nil {
		metrics.CountRAGQuery("error")
		return nil, nil, err
	}

	// 7. Verify dynamic citation links matching included chunks
	citationRegex := regexp.MustCompile(`\[Chunk ID: ([a-zA-Z0-9_\-]+)\]`)
	matches := citationRegex.FindAllStringSubmatch(aiResp.Content, -1)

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
		docList = append(docList, id)
	}
	entList := []string{}
	for id := range retrievedEntities {
		entList = append(entList, id)
	}

	// Overall confidence calculations
	overallConfidence := bestScore
	if strings.Contains(strings.ToLower(aiResp.Content), "insufficient information") {
		overallConfidence = 0.0
	}

	entry := &search.SearchHistoryEntry{
		OrgID:                orgID,
		Question:             question,
		Answer:               aiResp.Content,
		Confidence:           overallConfidence,
		SearchMode:           sq.SearchMode,
		PromptVersion:        "v1.0",
		ModelVersion:         s.aiProvider.Name(),
		RetrievalVersion:     "v1.0",
		ProcessingTimeMs:     int(time.Since(startTime).Milliseconds()),
		RetrievedChunkCount:  len(includedChunks),
		RetrievedEntityCount: len(entList),
		RetrievedDocs:        docList,
		RetrievedEntities:    entList,
		Feedback:             "",
		TokensUsed:           aiResp.TotalTokens,
	}

	// Record execution metrics in analytics & history DB
	_ = s.repo.SaveHistory(ctx, entry)
	s.analytics.LogSearchQuery(ctx, question, time.Since(startTime), len(includedChunks), len(matches))
	metrics.CountRAGQuery("answered")

	return entry, includedChunks, nil
}
