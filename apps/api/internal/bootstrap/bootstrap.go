package bootstrap

import (
	"bytes"
	"company-brain/api/internal/askbreno"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	actionsPkg "company-brain/api/internal/actions"

	agentApp "company-brain/api/internal/agent/application"
	agentAgents "company-brain/api/internal/agent/application/agents"
	agentTools "company-brain/api/internal/agent/application/tools"
	agentInfra "company-brain/api/internal/agent/infrastructure"
	agentHttp "company-brain/api/internal/agent/interfaces/http"
	agentDefsPkg "company-brain/api/internal/agentdefs"
	"company-brain/api/internal/ai/chunking"
	"company-brain/api/internal/ai/llmrouter"
	aiProviders "company-brain/api/internal/ai/providers"
	"company-brain/api/internal/ai/providers/anthropic"
	geminiProvider "company-brain/api/internal/ai/providers/gemini"
	openaiProvider "company-brain/api/internal/ai/providers/openai"
	"company-brain/api/internal/ai/providers/qwen"
	aiaccountsPkg "company-brain/api/internal/aiaccounts"
	"company-brain/api/internal/apidocs"
	assistantApp "company-brain/api/internal/application/assistant"
	calendarApp "company-brain/api/internal/application/calendar"
	appCollections "company-brain/api/internal/application/collections"
	appGraph "company-brain/api/internal/application/graph"
	appHygiene "company-brain/api/internal/application/hygiene"
	"company-brain/api/internal/application/importer"
	"company-brain/api/internal/application/knowledgeapi"
	appLifecycle "company-brain/api/internal/application/lifecycle"
	meetingsApp "company-brain/api/internal/application/meetings"
	zoomApp "company-brain/api/internal/application/meetings/zoom"
	notificationsApp "company-brain/api/internal/application/notifications"
	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/application/portability"
	appProvenance "company-brain/api/internal/application/provenance"
	quizApp "company-brain/api/internal/application/quiz"
	"company-brain/api/internal/application/search"
	"company-brain/api/internal/application/services"
	appSpaces "company-brain/api/internal/application/spaces"
	whatsappApp "company-brain/api/internal/application/whatsapp"
	approvalsPkg "company-brain/api/internal/approvals"
	artifactsPkg "company-brain/api/internal/artifacts"
	attentionPkg "company-brain/api/internal/attention"
	billingPkg "company-brain/api/internal/billing"
	brandsPkg "company-brain/api/internal/brands"
	businessbrainPkg "company-brain/api/internal/businessbrain"
	"company-brain/api/internal/cluster"
	"company-brain/api/internal/compliance"
	"company-brain/api/internal/config"
	connApp "company-brain/api/internal/connector/application"
	connInfra "company-brain/api/internal/connector/infrastructure"
	connIface "company-brain/api/internal/connector/interfaces"
	nangoPkg "company-brain/api/internal/connector/nango"
	connOAuth "company-brain/api/internal/connector/oauth"
	"company-brain/api/internal/connector/providers"
	connSched "company-brain/api/internal/connector/scheduler"
	connWebhooks "company-brain/api/internal/connector/webhooks"
	bridgePkg "company-brain/api/internal/contextbridge"
	"company-brain/api/internal/demoseed"
	"company-brain/api/internal/domain/repositories"
	domainSearch "company-brain/api/internal/domain/search"
	"company-brain/api/internal/events"
	"company-brain/api/internal/featureflags"
	"company-brain/api/internal/governance/access"
	labelsPkg "company-brain/api/internal/governance/labels"
	harnessPkg "company-brain/api/internal/harness"
	harnessOpc "company-brain/api/internal/harness/opencode"
	"company-brain/api/internal/health"
	"company-brain/api/internal/infrastructure/email"
	"company-brain/api/internal/infrastructure/extractor"
	infraGraph "company-brain/api/internal/infrastructure/graph"
	postgresSearch "company-brain/api/internal/infrastructure/search"
	"company-brain/api/internal/infrastructure/storage"
	"company-brain/api/internal/infrastructure/storage/local"
	"company-brain/api/internal/infrastructure/storage/s3"
	integrationsPkg "company-brain/api/internal/integrations"
	decisionApp "company-brain/api/internal/intelligence/decision"
	memoryApp "company-brain/api/internal/intelligence/memory/application"
	commitmentPkg "company-brain/api/internal/intelligence/memory/commitment"
	memoryInfra "company-brain/api/internal/intelligence/memory/infrastructure"
	memoryHttp "company-brain/api/internal/intelligence/memory/interfaces/http"
	planningApp "company-brain/api/internal/intelligence/planning"
	policyAdmin "company-brain/api/internal/intelligence/policy/administration"
	policyDecision "company-brain/api/internal/intelligence/policy/decision"
	policyEnforcement "company-brain/api/internal/intelligence/policy/enforcement"
	policyHttp "company-brain/api/internal/intelligence/policy/interfaces/http"
	reasoningApp "company-brain/api/internal/intelligence/reasoning"
	reflectionApp "company-brain/api/internal/intelligence/reflection"
	dochttp "company-brain/api/internal/interfaces/http"
	mcpRegistry "company-brain/api/internal/interfaces/mcp/registry"
	mcpServer "company-brain/api/internal/interfaces/mcp/server"
	mcpTools "company-brain/api/internal/interfaces/mcp/tools"
	mcpTransport "company-brain/api/internal/interfaces/mcp/transport"
	"company-brain/api/internal/logger"
	mcpcapturePkg "company-brain/api/internal/mcpcapture"
	mcpgatewayPkg "company-brain/api/internal/mcpgateway"
	"company-brain/api/internal/metering"
	"company-brain/api/internal/middleware"
	"company-brain/api/internal/observability/metrics"
	"company-brain/api/internal/observability/sentryhook"
	"company-brain/api/internal/observability/tracing"
	platformadminPkg "company-brain/api/internal/platformadmin"
	"company-brain/api/internal/plugin/manager"
	pushPkg "company-brain/api/internal/push"
	requestsPkg "company-brain/api/internal/requests"
	routinesPkg "company-brain/api/internal/routines"
	"company-brain/api/internal/security"
	skillsPkg "company-brain/api/internal/skills"
	teamPkg "company-brain/api/internal/team"
	"company-brain/api/internal/trust"
	"company-brain/api/internal/websearch/tavily"
	workspacePkg "company-brain/api/internal/workspace"
	workspacesecurityPkg "company-brain/api/internal/workspacesecurity"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Run boots up the API gateway server
func Run() {
	// 1. Load configuration (Fails fast on configuration issues)
	cfg, err := config.LoadConfig()
	if err != nil {
		fmt.Printf("Critical: failed to load configuration: %v\n", err)
		os.Exit(1)
	}

	// 2. Initialize Structured Logger
	logger.InitLogger(cfg.Log.Level, cfg.Log.Format)
	log := logger.Log()
	log.Info("Starting Company Brain API Monolith...", slog.String("env", cfg.App.Env))
	// Production refuses to boot on these (config.LoadConfig); elsewhere they
	// are tolerated but called out once.
	for _, w := range cfg.SecurityWarnings {
		log.Warn("SECURITY: not production-safe (tolerated because APP_ENV is not production): "+w, slog.String("env", cfg.App.Env))
	}

	// 2b. Initialize Sentry error tracking (no-op without SENTRY_DSN, mirroring
	// the frontend's env-gated setup).
	sentryFlush, err := sentryhook.Init(cfg.Log.SentryDSN, cfg.App.Env, cfg.Build.Version)
	if err != nil {
		log.Warn("Sentry initialization failed; continuing without error tracking", slog.Any("error", err))
	} else {
		defer sentryFlush()
	}

	// 3. Initialize Dependency Injection Container
	container, err := NewContainer(cfg)
	if err != nil {
		log.Error("Critical: failed to initialize dependencies", slog.Any("error", err))
		os.Exit(1)
	}
	defer container.Close()

	// 3a. The connecting role must not bypass Row-Level Security (superuser or
	// BYPASSRLS). Fatal in production, a one-time warning elsewhere.
	if err := checkDBRole(context.Background(), container.PG.Pool, cfg.App.Env, log); err != nil {
		log.Error("Critical: unsafe database role", slog.Any("error", err))
		container.Close()
		os.Exit(1)
	}

	// 3b. Initialize OpenTelemetry tracing (no-op without OTLP endpoint)
	tracingShutdown, err := tracing.Init(context.Background(), cfg.Build.Service, cfg.Build.Version, cfg.App.Env)
	if err != nil {
		log.Error("Critical: failed to initialize tracing", slog.Any("error", err))
		os.Exit(1)
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tracingShutdown(shutdownCtx)
	}()

	repos := container.RepoRegistry

	// 4. Initialize Extractor Registry — register format plugins
	extractorRegistry := extractor.NewRegistry()
	extractorRegistry.Register(extractor.NewTextExtractor())
	extractorRegistry.Register(extractor.NewDocxExtractor())
	extractorRegistry.Register(extractor.NewPPTXExtractor())
	extractorRegistry.Register(extractor.NewXLSXExtractor())
	extractorRegistry.Register(extractor.NewCSVExtractor())
	extractorRegistry.Register(extractor.NewHTMLExtractor())
	// The image extractor doubles as the OCR provider for scanned PDFs
	// (pages with no text layer are rendered to images and read by it).
	visionExtractor := extractor.NewImageVisionExtractor()
	extractor.SetMaxOCRPages(cfg.AI.OCRMaxPages)
	extractorRegistry.Register(extractor.WithPDFReader(extractor.NewPdfExtractorWithOCR(visionExtractor), extractor.NewGeminiPDFReader()))
	extractorRegistry.Register(visionExtractor)
	// Audio files are registered once the transcriber is built (below).

	// 5. Initialize Storage Provider — "local" (default) keeps files on disk;
	// "s3" targets any S3-compatible store (AWS S3, Cloudflare R2, MinIO).
	var storageSvc storage.Storage
	if cfg.App.Storage.Driver == "s3" {
		var err error
		storageSvc, err = s3.NewS3Storage(context.Background(), s3.Config{
			Endpoint:        cfg.App.Storage.S3Endpoint,
			Bucket:          cfg.App.Storage.S3Bucket,
			Region:          cfg.App.Storage.S3Region,
			AccessKeyID:     cfg.App.Storage.S3AccessKeyID,
			SecretAccessKey: cfg.App.Storage.S3SecretAccessKey,
		})
		if err != nil {
			log.Error("Critical: failed to initialize S3 storage", slog.Any("error", err))
			os.Exit(1)
		}
	} else {
		storagePath := cfg.App.StoragePath
		if storagePath == "" {
			storagePath = "./storage"
		}
		storageSvc = local.NewLocalStorage(storagePath)
	}

	// 6. Initialize Security Scanner (No-Op for MVP)
	scanner := security.NewNoOpScanner()

	// 7. Initialize Application Services — Ingestion
	jobSvc := services.NewProcessingJobService(repos.JobRepo)
	ingestionSvc := services.NewDocumentIngestionService(
		repos.DocRepo,
		repos.EvRepo,
		jobSvc,
		extractorRegistry,
		storageSvc,
		scanner,
		log,
	)

	// 8. Initialize AI provider(s) with routing + failover (H3.4). Qwen
	// (Alibaba DashScope, OpenAI-compatible) is primary; if ANTHROPIC_API_KEY
	// is set, Claude is registered as a fallback so a Qwen outage does not
	// take down generation. cfg.AI is populated from QWEN_* (GLM_* fallback).
	primaryLLM := qwen.New(qwen.Config{
		APIKey:  cfg.AI.APIKey,
		BaseURL: cfg.AI.APIBase,
		Model:   cfg.AI.ModelName,
	})
	// Additional providers (PE audit item 8: "Model selection") register the
	// same way Claude always has — present only when their key is set,
	// inert otherwise, same env-gated pattern as every other optional
	// integration in this codebase (Zoom, WhatsApp, Sentry).
	var fallbackLLMs []aiProviders.ModelProvider
	if anthropicKey := os.Getenv("ANTHROPIC_API_KEY"); anthropicKey != "" {
		fallbackLLMs = append(fallbackLLMs, anthropic.New(anthropic.Config{APIKey: anthropicKey, Model: os.Getenv("ANTHROPIC_MODEL")}))
	}
	if openaiKey := os.Getenv("OPENAI_API_KEY"); openaiKey != "" {
		fallbackLLMs = append(fallbackLLMs, openaiProvider.New(openaiProvider.Config{APIKey: openaiKey, Model: os.Getenv("OPENAI_MODEL")}))
	}
	if geminiKey := os.Getenv("GEMINI_API_KEY"); geminiKey != "" {
		fallbackLLMs = append(fallbackLLMs, geminiProvider.New(geminiProvider.Config{APIKey: geminiKey, Model: os.Getenv("GEMINI_MODEL")}))
	}
	var modelProvider aiProviders.ModelProvider = primaryLLM
	if len(fallbackLLMs) > 0 {
		modelProvider = aiProviders.NewRoutingProvider(log, primaryLLM, fallbackLLMs...)
		names := make([]string, len(fallbackLLMs))
		for i, f := range fallbackLLMs {
			names[i] = f.Name()
		}
		log.Info("AI generation routing enabled", slog.String("primary", primaryLLM.Name()), slog.Any("fallbacks", names))
	}

	// 9. Initialize Document Chunker
	chunker := chunking.NewRecursiveChunker(chunking.DefaultConfig)

	// 9b. Initialize Graph Projection & Sync components
	graphRepo := infraGraph.NewNeo4jRepository(container.Neo4j, container.PG.Pool, appGraph.NewSimpleCanonicalizer())
	syncSvc := appGraph.NewSyncService(graphRepo)
	projectionSvc := appGraph.NewProjectionService(syncSvc, repos.AIEntityRepo, repos.AIRelationRepo, log)
	twinSvc := appGraph.NewTwinService(graphRepo)

	// 10. Initialize AI Pipeline Service
	aiPipeline := services.NewAIPipelineService(
		repos.DocRepo,
		repos.EvRepo,
		repos.JobRepo,
		repos.AIEntityRepo,
		repos.AIRelationRepo,
		repos.AIAnalysisRepo,
		projectionSvc,
		modelProvider,
		chunker,
		log,
	)

	// 11. Initialize the Background AI Worker pool.
	// Leader election makes the background singletons (connector scheduler,
	// routines, …) safe to run on every replica — only the lock holder acts
	// (H2.6). The AI worker needs no leader: jobs are claimed with
	// FOR UPDATE SKIP LOCKED under a lease (migration 089), so every replica
	// runs a pool of AI_WORKER_CONCURRENCY workers (default 3). The pool is
	// started below, once capture, embeddings and entity resolution are wired
	// — a job claimed earlier would run with half a pipeline.
	leaderElector := cluster.NewLeader(container.PG.Pool)
	featureFlags := featureflags.NewService(container.PG.Pool)
	aiWorker := services.NewAIWorkerService(aiPipeline, log)
	if n, convErr := strconv.Atoi(os.Getenv("AI_WORKER_CONCURRENCY")); convErr == nil && n > 0 {
		aiWorker.SetConcurrency(n)
	}
	workerCtx := context.Background()
	cancelWorker := context.CancelFunc(func() {})
	defer func() { cancelWorker() }()

	// 11b. Initialize Graph Explorer services
	explorerSvc := appGraph.NewExplorerService(graphRepo)
	searchSvc := appGraph.NewSearchService(graphRepo)
	statsSvc := appGraph.NewStatisticsService(graphRepo)

	// 11c. Initialize Embeddings & Similarity Providers
	var embedder domainSearch.EmbeddingProvider = postgresSearch.NewMockEmbeddingProvider()
	usingMockEmbeddings := true
	if cfg.AI.APIKey != "" {
		embedder = postgresSearch.NewGLMEmbeddingProvider(cfg.AI.APIKey, cfg.AI.APIBase)
		usingMockEmbeddings = false
	}
	if usingMockEmbeddings {
		// Loud banner (H3.4): mock embeddings return random vectors, so
		// semantic search results are meaningless. Never run this in prod.
		log.Warn("⚠️  MOCK EMBEDDINGS ACTIVE — semantic search returns random vectors; set QWEN_API_KEY for real retrieval")
		if cfg.App.Env == "production" {
			log.Error("Critical: mock embeddings in production is not permitted")
			os.Exit(1)
		}
	}
	similarityProvider := postgresSearch.NewPostgresSimilarityProvider(container.PG)
	// Augmented Browsing (PE audit items 5-6): gated off by default via
	// featureFlags until a privacy policy is published — see
	// BrowsingHandler.Match's doc comment.
	browsingHandler := dochttp.NewBrowsingHandler(featureFlags, embedder, similarityProvider, repos.DocRepo)

	// Wire embedding indexing into the AI pipeline (stage 13c): without this,
	// extracted documents are never embedded and semantic retrieval finds
	// nothing — Ask Brain degrades to lexical/graph matches only.
	embeddingSvc := search.NewEmbeddingService(postgresSearch.NewPostgresSearchRepository(container.PG), embedder)
	aiPipeline.SetEvidenceIndexer(embeddingSvc)
	// Scans and recordings are read here, in the background, not in the upload request.
	aiPipeline.SetStoredExtractor(ingestionSvc)
	// Sections of a document are embedded and analysed a few at a time.
	aiPipeline.SetChunkConcurrency(cfg.AI.ChunkConcurrency)
	aiPipeline.SetMaxAnalysedSections(cfg.AI.MaxAnalysedSections)

	// 11d. Initialize Retrievers
	keywordRetriever := search.NewKeywordRetriever(container.PG)
	semanticRetriever := search.NewSemanticRetriever(embedder, similarityProvider)
	// One read rule (spaces AND sensitivity labels) for every non-SQL seam:
	// graph triples, memory recall, MCP tools.
	readAccess := access.NewChecker(container.PG.Pool)
	browsingHandler.SetAccess(readAccess)
	graphRetriever := search.NewGraphRetriever(repos.GraphRepo, readAccess)
	metadataRetriever := search.NewMetadataRetriever(container.PG)
	hybridRetriever := search.NewHybridRetriever(keywordRetriever, semanticRetriever, graphRetriever, metadataRetriever)
	hybridRetriever.SetLogger(log)
	// Fusion is config-switchable so the eval set can A/B it (8C); the default
	// is the weighted sum this pipeline has always used, so an unchanged
	// environment gets unchanged answers.
	fusion := search.ParseFusion(cfg.Search.Fusion, float64(cfg.Search.RRFK))
	hybridRetriever.SetFusion(fusion)
	if fusion.UsesRRF() {
		log.Info("retrieval fusion: reciprocal-rank", "k", fusion.K)
	}

	// 11e. Initialize Trust Subsystem & Observability
	trustEngine := trust.NewTrustEngine(container.PG, primaryLLM, log)
	// Independent grounding auditor (H3.3): when Claude is configured, grade
	// grounding with a different model than the one that generated the answer.
	if anthropicKey := os.Getenv("ANTHROPIC_API_KEY"); anthropicKey != "" {
		trustEngine.SetAuditProvider(anthropic.New(anthropic.Config{APIKey: anthropicKey, Model: os.Getenv("ANTHROPIC_MODEL")}))
		log.Info("independent grounding auditor enabled (Claude)")
	}
	telemetryCollector := trust.NewTelemetryCollector(trustEngine, log)

	// 11f. Initialize RAG Subsystem
	queryAnalyzer := search.NewQueryAnalyzer()
	rankingSvc := search.NewRankingService(container.PG)
	rankingSvc.SetFusion(fusion)
	contextBuilder := search.NewContextBuilder(container.PG)
	promptBuilder := search.NewPromptBuilder()
	analyticsSvc := search.NewAnalyticsService(log)
	answerSvc := search.NewAnswerService(
		queryAnalyzer,
		hybridRetriever,
		rankingSvc,
		contextBuilder,
		promptBuilder,
		modelProvider,
		repos.SearchRepo,
		analyticsSvc,
		trustEngine,
		telemetryCollector,
	)
	// Usage metering (H5.4): the answer path records billable usage.
	meterSvc := metering.NewService(container.PG.Pool)
	answerSvc.SetMeter(meterSvc)
	// Library catalog (PE): lets the assistant answer questions about the
	// collection itself, not just its chunk contents.
	answerSvc.SetCatalog(postgresSearch.NewPostgresCatalogProvider(container.PG))
	// Web-augmented chat (Phase 2): optional, like the Anthropic fallback
	// above — enabled only when a key is present, silently absent otherwise.
	if tavilyKey := os.Getenv("TAVILY_API_KEY"); tavilyKey != "" {
		answerSvc.SetWebSearch(tavily.New(tavily.Config{APIKey: tavilyKey, BaseURL: os.Getenv("TAVILY_API_BASE")}))
		log.Info("web-augmented chat enabled (Tavily)")
	}
	ingestionSvc.SetMeter(meterSvc)
	// Hash and URL dedupe only point a caller at an item they may read.
	ingestionSvc.SetReadAccess(readAccess)
	usageHandler := dochttp.NewUsageHandler(meterSvc)
	complianceSvc := compliance.NewService(container.PG.Pool)
	complianceHandler := dochttp.NewComplianceHandler(complianceSvc)

	transcriber, err := aiProviders.NewTranscriber(cfg.Transcribe)
	if err != nil {
		log.Warn("Pluggable transcriber not configured:", slog.String("error", err.Error()))
	}
	captureSvc := services.NewCaptureService(
		repos.DocRepo,
		repos.EvRepo,
		repos.JobRepo,
		meterSvc,
		transcriber,
		log,
	)
	aiPipeline.SetCaptureService(captureSvc)
	// Links that serve a file (PDF, Office, CSV, image) are read with the
	// upload extractors rather than readability.
	captureSvc.SetExtractors(extractorRegistry)
	captureSvc.SetReadAccess(readAccess)
	// Uploaded audio (M4A/MP3/WAV/OGG) is transcribed by the same provider
	// /voice/transcribe uses; without one that accepts files, audio uploads
	// are refused with a clear message.
	var audioTranscriber extractor.AudioTranscriber
	if transcriber != nil && transcriber.SupportsLocalFile() {
		audioTranscriber = audioTranscriberAdapter{t: transcriber}
	}
	extractorRegistry.Register(extractor.NewAudioExtractor(audioTranscriber))
	uploadLimitsHandler := dochttp.NewUploadLimitsHandler(audioTranscriber != nil, visionExtractor.Configured())
	browsingHandler.SetVisionConfigured(visionExtractor.Configured())
	captureHandler := dochttp.NewCaptureHandler(captureSvc)
	captureHandler.SetRetrier(aiPipeline)
	browsingHandler.SetCaptureService(captureSvc)
	browsingHandler.SetRetrier(aiPipeline)
	browsingHandler.SetIngestionService(ingestionSvc)

	// Meeting minutes (PE Phase E): transcript -> LLM minutes (summary, decisions,
	// action items). Reuses the generation provider and the text ingestor; audio
	// uploads reuse the same transcriber the capture pipeline uses (when wired).
	meetingSvc := meetingsApp.NewService(container.PG, modelProvider, services.NewConnectorContentSink(ingestionSvc))
	voiceHandler := dochttp.NewVoiceHandler(transcriber)
	// Mobile quick capture, photo: a fresh extractor (config only, no shared
	// state) reused for the same "describe what's in this image" job Teach
	// Breno's frame reading does.
	photoHandler := dochttp.NewPhotoHandler(extractor.NewImageVisionExtractor())
	if transcriber != nil {
		meetingSvc.SetTranscriber(transcriber)
	}
	meetingSvc.SetDocTagger(repos.DocRepo)
	meetingSvc.SetAutoAnalysis(true)
	meetingHandler := dochttp.NewMeetingHandler(meetingSvc)
	zoomWebhookHandler := dochttp.NewZoomWebhookHandler(cfg.Zoom, meetingSvc)
	zoomWebhookHandler.SetAccounts(zoomApp.NewAccountStore(container.PG.Pool))

	// WhatsApp capture (PE Phase G): links through the same capture pipeline
	// as a pasted URL, voice notes through the same transcriber as everything
	// else, plain text as a note — built ahead of Meta Business verification,
	// inert until cfg.WhatsApp is fully set.
	whatsappSvc := whatsappApp.NewService(container.PG, captureSvc, services.NewConnectorContentSink(ingestionSvc), repos.DocRepo)
	if transcriber != nil {
		whatsappSvc.SetTranscriber(transcriber)
	}
	if cfg.WhatsApp.AccessToken != "" && cfg.WhatsApp.PhoneNumberID != "" {
		whatsappSvc.SetClient(whatsappApp.NewClient(cfg.WhatsApp.PhoneNumberID, cfg.WhatsApp.AccessToken))
	}
	whatsappLinkHandler := dochttp.NewWhatsAppLinkHandler(cfg.WhatsApp, whatsappSvc)
	whatsappWebhookHandler := dochttp.NewWhatsAppWebhookHandler(cfg.WhatsApp, whatsappSvc)

	// Scheduled notifications: NotificationAgent creates the "not yet due"
	// half (a row in scheduled_notifications); this scheduler is the "fire it
	// when the time is due" half, delivering into the previously-dormant
	// notifications inbox table (migration 008) every 30s, plus WhatsApp
	// best-effort when the org has one linked. Available to both personal and
	// organization accounts — a reminder isn't an organization concept the
	// way connecting external tools or org policy is.
	notificationsSvc := notificationsApp.NewService(container.PG)
	notificationsSvc.SetWhatsAppSender(whatsappApp.NewNotificationSender(whatsappSvc))
	notificationsScheduler := notificationsApp.NewScheduler(notificationsSvc, log)
	notificationsScheduler.Start()
	defer notificationsScheduler.Stop()
	notificationHandler := dochttp.NewNotificationHandler(notificationsSvc)

	// Quiz (PE Phase 5): generates multiple-choice questions from a card's own
	// AI summary, reusing the same generation provider as everything else.
	quizSvc := quizApp.NewService(container.PG, modelProvider)
	frontendURL := os.Getenv("FRONTEND_URL")
	if frontendURL == "" {
		frontendURL = "http://localhost:3000"
	}
	quizHandler := dochttp.NewQuizHandler(quizSvc, frontendURL)

	// 12. Initialize HTTP Handlers
	documentHandler := dochttp.NewDocumentHandler(
		ingestionSvc,
		repos.DocRepo,
		repos.JobRepo,
		meterSvc,
		log,
	)
	// Knowledge spaces + per-object sharing (ADR-010): document reads and the
	// retrieval arms apply the space predicate; the pipeline stays org-wide.
	spacesSvc := appSpaces.NewService(container.PG, log)
	documentHandler.SetSpaces(spacesSvc)
	documentHandler.SetAnalysisRepo(repos.AIAnalysisRepo)
	documentHandler.SetEvidenceRepo(repos.EvRepo)
	documentHandler.SetEntityRepo(repos.AIEntityRepo)
	documentHandler.SetPublicBaseURL(frontendURL)
	documentHandler.SetModelProvider(modelProvider)
	documentHandler.SetGraphRepo(repos.GraphRepo)
	spacesHandler := dochttp.NewSpacesHandler(spacesSvc)
	// Collections (PE audit item 1b): user-curated groups of library items,
	// distinct from spaces (org-admin-gated visibility control).
	collectionsSvc := appCollections.NewService(container.PG)
	collectionsHandler := dochttp.NewCollectionsHandler(collectionsSvc)
	collectionsHandler.SetSpaces(spacesSvc)

	// Item lifecycle (M2): trash/restore/purge, rename, sensitivity and
	// visibility, note versions, owners on responses. Purge removes the
	// stored file and the Neo4j projection too.
	lifecycleSvc := appLifecycle.NewService(container.PG, log)
	lifecycleSvc.SetFileStore(storageSvc)
	if gp, ok := graphRepo.(appLifecycle.GraphPurger); ok && container.Neo4j != nil {
		lifecycleSvc.SetGraphPurger(gp)
	}
	documentHandler.SetLifecycle(lifecycleSvc)
	// M5: where synced items came from, and keeping them in step with it.
	provenanceStore := appProvenance.NewStore(container.PG)
	documentHandler.SetProvenance(provenanceStore)
	documentHandler.SetReadAccess(readAccess)

	// Knowledge pruning (P8): daily sweep + on-demand admin endpoint. Each
	// pass also purges trash older than 30 days (skipped under legal hold).
	// The sweep is gated to one replica per tick; every step in it is
	// idempotent, so a lost lock only means the next tick does the work.
	hygieneSvc := appHygiene.NewService(container.PG, log)
	hygieneSvc.SetPurger(lifecycleSvc)
	hygieneSvc.StartScheduler(workerCtx, leaderElector, cluster.KeyHygieneSweep, 24*time.Hour)
	hygieneHandler := dochttp.NewHygieneHandler(hygieneSvc)
	processingHandler := dochttp.NewProcessingHandler(
		aiPipeline,
		repos.DocRepo,
		repos.JobRepo,
		repos.AIEntityRepo,
		repos.AIRelationRepo,
		repos.AIAnalysisRepo,
		log,
	)
	processingHandler.SetSpaces(spacesSvc)
	processingHandler.SetAccess(readAccess)
	graphHandler := dochttp.NewGraphHandler(
		explorerSvc,
		searchSvc,
		statsSvc,
		twinSvc,
		log,
	)
	searchHandler := dochttp.NewSearchHandler(
		answerSvc,
		hybridRetriever,
		queryAnalyzer,
		repos.SearchRepo,
		meterSvc,
	)
	// Streaming answers ship dark: the streaming_answers flag fails closed
	// until enabled per org (H5.3 progressive delivery).
	searchHandler.SetFlags(featureFlags)
	searchHandler.SetProvenance(provenanceStore)
	// A result row names the item it came from; without this every row is an
	// anonymous passage. Optional by design — the handler degrades to untitled.
	searchHandler.SetItemTitles(postgresSearch.NewPostgresItemTitles(container.PG))
	trustHandler := dochttp.NewTrustHandler(trustEngine)
	decisionsHandler := dochttp.NewDecisionsHandler(container.PG)

	// G8 Initialize Event-Driven Enterprise Nervous System
	eventBus := events.NewAsynchronousEventBus(container.PG.Pool, log)
	eventStore := events.NewEventSourcedStore(container.PG.Pool)
	eventHandler := dochttp.NewEventHandler(eventBus, eventStore, container.PG.Pool)
	eventBus.Start()
	defer eventBus.Stop()

	// Transactional outbox dispatcher (H2.1): drains durably-committed events
	// to the bus. Leader-elected via advisory lock, so it is safe to run on
	// every replica — only one dispatches at a time.
	outboxDispatcher := events.NewOutboxDispatcher(container.PG.Pool, eventBus, log)
	outboxCtx, cancelOutbox := context.WithCancel(context.Background())
	go outboxDispatcher.Run(outboxCtx)
	defer cancelOutbox()

	// 12b. Initialize Platform Security & Admin Subsystems
	jwtProvider, err := security.NewJWTProvider(os.Getenv("JWT_SECRET"))
	if err != nil {
		log.Error("Critical: JWT configuration invalid", slog.Any("error", err))
		os.Exit(1)
	}
	hasher := security.NewPasswordHasher()

	uploadLimitsHandler.SetTokenIssuer(jwtProvider)
	authSvc := platform.NewAuthService(container.PG, jwtProvider, hasher)
	userSvc := platform.NewUserService(container.PG, hasher)
	// Cipher for secrets at rest (provider API keys, connector credentials). Nil
	// if no key configured — provider keys can't be stored, and connector
	// credentials fall back to being stored unencrypted.
	credCipher, cipherErr := security.NewCipherFromEnv()
	if cipherErr != nil {
		if config.IsProduction(cfg.App.Env) {
			// LoadConfig already refuses this; never fall back to plaintext
			// credentials in production even if that check is bypassed.
			log.Error("Critical: CREDENTIAL_ENCRYPTION_KEY is required in production", slog.Any("error", cipherErr))
			os.Exit(1)
		}
		credCipher = nil // already warned via cfg.SecurityWarnings
	}
	providerSvc := platform.NewProviderService(container.PG, credCipher)
	settingsSvc := platform.NewSettingsService(container.PG)
	auditSvc := platform.NewAuditService(container.PG)

	// Optional SSO: enable OIDC login when an issuer + client are configured.
	if issuer := os.Getenv("OIDC_ISSUER"); issuer != "" {
		oidcAuth, oidcErr := platform.NewOIDCAuthenticator(context.Background(), issuer, os.Getenv("OIDC_CLIENT_ID"))
		if oidcErr != nil {
			log.Error("Critical: OIDC configuration invalid", slog.Any("error", oidcErr))
			os.Exit(1)
		}
		authSvc.SetOIDCVerifier(oidcAuth)
		authSvc.SetOIDCFrontChannel(oidcAuth.FrontChannel())
		log.Info("SSO enabled via OIDC issuer", slog.String("issuer", issuer))
	}

	// Self-serve "Continue with Google" — independent of enterprise SSO
	// above: hardcoded Google issuer, and (unlike LoginWithOIDC) auto-creates
	// a personal account on a first-time identity.
	if googleClientID := os.Getenv("GOOGLE_CLIENT_ID"); googleClientID != "" {
		googleAuth, googleErr := platform.NewOIDCAuthenticator(context.Background(), "https://accounts.google.com", googleClientID)
		if googleErr != nil {
			log.Error("Google login configuration invalid — disabling", slog.Any("error", googleErr))
		} else {
			authSvc.SetGoogleAuth(googleAuth)
			log.Info("Google login enabled")
		}
	}

	// Self-serve "Continue with GitHub" — classic OAuth2 code exchange
	// (GitHub has no OIDC/id_token flow), same auto-provisioning rule as Google.
	if githubClientID := os.Getenv("GITHUB_CLIENT_ID"); githubClientID != "" {
		githubAuth, githubErr := platform.NewGitHubAuthenticator(githubClientID, os.Getenv("GITHUB_CLIENT_SECRET"))
		if githubErr != nil {
			log.Error("GitHub login configuration invalid — disabling", slog.Any("error", githubErr))
		} else {
			authSvc.SetGitHubAuth(githubAuth)
			log.Info("GitHub login enabled")
		}
	}

	authMiddleware := middleware.NewAuthMiddleware(jwtProvider, container.PG, container.Redis)
	rateLimiter := middleware.NewRateLimiter(container.Redis, log)
	// Audit the state-changing PE surfaces (org, invitations, sharing, MCP tokens,
	// meetings), which mutate tenant state but previously left no trail.
	auditMw := middleware.NewAuditMiddleware(auditSvc)
	idempotency := middleware.NewIdempotency(container.Redis)

	invitationSvc := platform.NewInvitationService(container.PG)

	// Transactional email (Resend): wires verification/welcome, and — as a
	// byproduct — the password-reset and invitation senders, which have had
	// unimplemented interfaces since before this ran (dev-only token logging).
	// The deletion receipt rides on the same client: it is the last message an
	// erased account or workspace receives, and without Resend it is logged.
	var receiptMailer workspacesecurityPkg.ReceiptMailer
	if resendKey := os.Getenv("RESEND_API_KEY"); resendKey != "" {
		emailFrom := os.Getenv("EMAIL_FROM")
		if emailFrom == "" {
			emailFrom = "Breno <onboarding@resend.dev>"
		}
		emailClient := email.NewClient(resendKey, emailFrom, frontendURL)
		authSvc.SetVerificationSender(emailClient)
		authSvc.SetWelcomeSender(emailClient)
		authSvc.SetPasswordResetSender(emailClient)
		invitationSvc.SetSender(emailClient)
		receiptMailer = emailClient
		log.Info("Transactional email enabled via Resend")
	} else {
		log.Warn("RESEND_API_KEY not set — verification/welcome/reset/invitation emails will only be logged, not sent")
	}
	portabilitySvc := portability.NewService(
		container.PG,
		repos.DocRepo,
		repos.EvRepo,
		repos.AIEntityRepo,
		repos.AIRelationRepo,
		repos.AIAnalysisRepo,
		services.NewConnectorContentSink(ingestionSvc),
	)

	authHandler := dochttp.NewAuthHandler(authSvc)
	demoAccessSvc := platform.NewDemoAccessService(container.PG, authSvc)
	demoAccessHandler := dochttp.NewDemoAccessHandler(demoAccessSvc)
	invitationHandler := dochttp.NewInvitationHandler(invitationSvc)
	portabilityHandler := dochttp.NewPortabilityHandler(portabilitySvc)
	// Downloads are GETs, which the group's AuditMiddleware skips, so the
	// handler writes those entries itself.
	portabilityHandler.SetAudit(auditSvc)
	// "Download my data" rides on the same compliance queries the admin DSR
	// export uses, so the two answers to "what do you hold about me" agree.
	portabilitySvc.SetAccountExporter(complianceSvc)
	adminHandler := dochttp.NewAdminHandler(userSvc, providerSvc, settingsSvc, auditSvc)
	// Runtime AI credential manager: lets the Settings AI panel apply a key to
	// the live generation + embedding providers (no restart) and validate keys.
	var glmEmbedder *postgresSearch.GLMEmbeddingProvider
	if p, ok := embedder.(*postgresSearch.GLMEmbeddingProvider); ok {
		glmEmbedder = p
	}
	// Per-agent LLM resolver: reads the org provider registry + agent bindings,
	// falling back to the env-configured modelProvider. Agents resolve their
	// provider through this (Phase 3+); the credential manager invalidates its
	// cache on registry changes.
	agentModelResolver := llmrouter.NewResolver(container.PG, credCipher, modelProvider)
	// Your AI accounts (087): the workspace's own keys, tried in order before credits.
	aiAccountsSvc := aiaccountsPkg.NewService(container.PG.Pool, credCipher)
	agentModelResolver.SetAccounts(aiAccountsSvc)
	aiAccountsHandler := aiaccountsPkg.NewHandler(aiAccountsSvc)
	adminHandler.SetAIManager(&aiCredentialManager{gen: primaryLLM, emb: glmEmbedder, resolver: agentModelResolver})
	// PE audit item 8 ("Model selection"): chat now respects an org's chosen
	// default provider the same way Agent Runtime agents already do, reusing
	// this same resolver rather than a second one.
	answerSvc.SetResolver(agentModelResolver)
	scimHandler := dochttp.NewSCIMHandler(userSvc)

	// 12c. Initialize Connector Framework
	connectorRepo := connInfra.NewPostgresConnectorRepository(container.PG.Pool)
	if credCipher != nil {
		connectorRepo.SetCredentialCipher(credCipher)
	}
	connectorRegistry := connApp.NewConnectorRegistry()
	connectorBus := connApp.NewEventBus()

	// Register all provider adapters (providers.All is the one list the
	// catalog-honesty tests also walk).
	for _, newProvider := range providers.All() {
		connectorRegistry.RegisterFactory(newProvider)
	}

	connectorEngine := connApp.NewSyncEngine(connectorRegistry, connectorRepo, connectorBus, log)
	connectorEngine.SetMeter(meterSvc)
	// Feed synced connector content into the ingestion pipeline — this is the
	// Provider → Normalization → AcquisitionRequest → pipeline path; without
	// it, synced items are counted and dropped.
	connectorSink := services.NewConnectorContentSink(ingestionSvc)
	connectorSink.SetProvenanceStore(provenanceStore)
	connectorEngine.SetContentSink(connectorSink)

	// Canonical entity resolution (035): stage 12 maps mentions onto canonical
	// identities (exact → alias → trigram; ambiguous pairs go to the human
	// merge queue) so the graph stops fragmenting into surface forms.
	entityResolver := appGraph.NewEntityResolver(container.PG, log)
	aiPipeline.SetEntityResolver(entityResolver)

	// 11'. Start the AI worker pool now that the pipeline is fully wired.
	cancelWorker = aiWorker.Start(workerCtx)

	// Temporal point-in-time queries (036) read the Postgres edge store.
	graphHandler.SetRelationshipRepo(repos.AIRelationRepo)
	graphHandler.SetMergeService(appGraph.NewMergeService(container.PG, log))
	// P4.5: co-occurrence relationship proposals + embedding merge candidates.
	graphHandler.SetDiscoveryService(appGraph.NewDiscoveryService(container.PG, embedder, log))
	// Durable sync queue (092): every replica runs the scheduler (enqueue is
	// idempotent and serialized in the database, so no leader is needed) and
	// a bounded worker pool that claims jobs under a lease.
	syncCfg := loadSyncSettings(log)
	syncQueue := connInfra.NewPGQueue(container.PG.Pool, syncCfg.queue)
	connectorEngine.SetQueue(syncQueue)
	connectorEngine.SetRouteRecorder(syncQueue)
	connectorEngine.SetMaxBatches(syncCfg.maxBatches)

	// Per-provider request budgets (9A): keep the sync path inside each
	// provider's published API limit rather than learning about it from a 429.
	// Redis is required — a per-process bucket would hand every replica its own
	// full budget, which is the limit this exists to enforce — so without one
	// the engine syncs unbudgeted and says so once.
	if syncCfg.budgetEnabled {
		if container.Redis == nil || container.Redis.Client == nil {
			log.Warn("SYNC_REQUEST_BUDGET is on but there is no Redis; provider request budgets are disabled")
		} else if budget, err := connectorBudget(connectorRegistry, container.Redis.Client, syncCfg, log); err != nil {
			// Not fatal: an unbudgeted sync path still works, it just finds out
			// about a provider's limit the way it used to. Refusing to boot
			// over it would turn a wiring problem into an outage.
			log.Error("could not wire the connector request budget; provider request rates are unbounded",
				slog.Any("error", err))
		} else {
			connectorEngine.SetRequestBudget(budget)
		}
	}
	syncWorkers := connApp.NewWorkerPool(connectorEngine, syncQueue, syncCfg.pool, log)
	connectorScheduler := connSched.NewScheduler(syncQueue, syncCfg.sched, log)
	connectorScheduler.OnEnqueued(syncWorkers.Wake)
	connectorEngine.SetOnEnqueue(syncWorkers.Wake)
	webhookCtl := connWebhooks.NewWebhookController(connectorRegistry, connectorRepo, connectorBus, log)
	webhookCtl.SetSyncRouting(syncQueue, connectorEngine, syncCfg.debounce, syncWorkers.Wake)
	// Slack's message_deleted / message_changed events name one message each;
	// they are applied to that item directly rather than queued as a sync.
	webhookCtl.SetItemApplier(connectorEngine)
	connectorHandler := connIface.NewConnectorHandler(connectorRepo, connectorEngine, connectorRegistry, webhookCtl, log)
	connectorHandler.SetConnectionItems(provenanceStore)

	// "Login with X" OAuth for connectors that support it (GitHub, Slack,
	// the Microsoft family, Salesforce). apiBaseURL must match this
	// deployment's public origin — it's baked into every provider's
	// callback URL and must exactly match what's registered in that
	// provider's own OAuth app settings.
	apiBaseURL := os.Getenv("API_BASE_URL")
	if apiBaseURL == "" {
		apiBaseURL = "http://localhost:8080"
	}
	if oauthStateSigner, err := connOAuth.NewStateSigner(os.Getenv("JWT_SECRET")); err != nil {
		log.Warn("connector OAuth disabled: could not create state signer", "error", err)
	} else {
		connectorHandler.SetOAuth(connOAuth.NewRegistry(apiBaseURL), oauthStateSigner, frontendURL)
	}

	// Initialize Intelligence Memory Subsystem
	memoryRepo := memoryInfra.NewPostgresMemoryRepository(container.PG.Pool)

	// The v2 knowledge export (Phase 7A) reads memory records and original
	// uploads as well as item metadata, so it needs these two. Wiring them
	// here rather than into the constructor keeps the v1 bundle API — which
	// callers still use — constructible without them.
	portabilitySvc.SetArchiveDeps(memoryRepo, storageSvc)

	// The knowledge importer (Phase 7B) is the other half: it reads an archive
	// — ours, an Obsidian vault, a Notion export — and puts it through the same
	// ingestion pipeline as an upload, so imported knowledge is indexed,
	// embedded and governed exactly like knowledge that arrived any other way.
	// It needs the pipeline, the memory repository and object storage, all of
	// which exist by now.
	importSvc := importer.NewService(container.PG, ingestionSvc, repos.DocRepo, collectionsSvc, memoryRepo, storageSvc)
	portabilityHandler.SetImports(importSvc)

	memoryBus := memoryApp.NewEventBus()
	memoryEngine := memoryApp.NewMemoryEngine(memoryRepo, container.PG.Pool, memoryBus, 30.0)
	memorySubscriber := events.NewMemoryEventSubscriber(memoryEngine, eventBus, log)
	memorySubscriber.Start(context.Background())

	// P3.4: expiring working memories are LLM-compressed into long-term
	// digests during consolidation instead of vanishing at TTL.
	memoryEngine.SetSummarizer(&providerSummarizer{provider: modelProvider})
	// 039: semantic memory recall — values embedded on observe.
	memoryEngine.SetEmbedder(embedder)
	memoryWorkerPool := memoryApp.NewWorkerPool(memoryEngine, log)
	memoryWorkerPool.Start()
	defer memoryWorkerPool.Stop()
	memoryHandler := memoryHttp.NewMemoryHandler(memoryEngine)
	browsingHandler.SetMemoryEngine(memoryEngine)
	documentHandler.SetMemoryEngine(memoryEngine)
	meetingSvc.SetMemoryEngine(memoryEngine)

	// P3.1: memory-aware context assembly on the answer path, flag-gated per
	// org (context_orchestrator) so G3 can A/B it with everything else equal.
	// P4: user feedback on answers reinforces/demotes the answer's memory,
	// and corrections become durable authoritative knowledge.
	learningSvc := search.NewLearningService(container.PG, memoryEngine, log)
	learningSvc.SetConflictLogger(trustEngine)
	searchHandler.SetLearningService(learningSvc)
	trustHandler.SetLearningService(learningSvc)

	// P4.1: pre-delivery verifier loop (critic_loop flag).
	answerSvc.SetCritic(search.NewCriticService(modelProvider, featureFlags, log))

	contextOrchestrator := search.NewContextOrchestrator(memoryEngine, featureFlags, log)
	contextOrchestrator.SetGraphSource(search.NewResolverGraphSource(entityResolver, appGraph.NewGraphReasoner(container.PG, log)))
	contextOrchestrator.SetAccessFilter(readAccess)
	answerSvc.SetContextOrchestrator(contextOrchestrator)

	// Initialize MCP Subsystem
	mcpReg := mcpRegistry.NewToolRegistry()
	// Only real, workspace-scoped tools are registered (RegisterKnowledgeTools,
	// below, once their services exist); nothing simulated is reachable from
	// any MCP transport.

	mcpSrv := mcpServer.NewServer(mcpReg, log)
	mcpSSETransport := mcpTransport.NewSSETransport(mcpSrv)
	// External AI access (PE Phase D): long-lived scoped tokens + a stateless
	// HTTP JSON-RPC endpoint outside the session-JWT middleware.
	mcpTokenSvc := platform.NewMCPTokenService(container.PG)
	// Public REST API: the same personal access tokens work on the routes in
	// middleware.PublicAPIRoutes (scope-checked, rate-limited per token and
	// per IP, write/export calls audit-logged); every other route refuses them.
	authMiddleware.SetAPITokens(middleware.APITokenConfig{
		Verify: func(ctx context.Context, raw string) (uuid.UUID, uuid.UUID, []string, error) {
			id, err := mcpTokenSvc.VerifyToken(ctx, raw)
			if err != nil {
				return uuid.Nil, uuid.Nil, nil, err
			}
			return id.OrgID, id.UserID, id.Scopes, nil
		},
		Limiter: rateLimiter,
		Audit:   auditSvc,
	})
	mcpTokenHandler := dochttp.NewMCPTokenHandler(mcpTokenSvc)
	// Streamable HTTP MCP endpoint (mounted at /mcp and /api/v1/mcp/external).
	// Session ids are HMAC-signed and self-validating, and ended sessions are
	// shared through Redis, so any replica serves any request (no sticky
	// sessions). The signing secret is MCP_SESSION_SECRET, else derived from
	// JWT_SECRET, both shared by every replica.
	mcpSessionSecret := os.Getenv("MCP_SESSION_SECRET")
	if mcpSessionSecret == "" {
		mcpSessionSecret = os.Getenv("JWT_SECRET")
	}
	if mcpSessionSecret == "" {
		log.Warn("MCP sessions signed with a per-process key: set MCP_SESSION_SECRET (or JWT_SECRET) when running more than one replica")
	}
	mcpOrigins := []string{frontendURL, apiBaseURL}
	for _, o := range strings.Split(os.Getenv("MCP_ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			mcpOrigins = append(mcpOrigins, o)
		}
	}
	mcpHTTP := mcpTransport.NewStreamableHTTP(mcpSrv, mcpTokenSvc, mcpTransport.StreamableOptions{
		Codec:               mcpTransport.NewSessionCodec([]byte(mcpSessionSecret), 24*time.Hour),
		Ender:               mcpTransport.NewRedisSessionEnder(container.Redis.Client),
		AllowedOrigins:      mcpOrigins,
		ResourceMetadataURL: strings.TrimRight(apiBaseURL, "/") + "/.well-known/oauth-protected-resource",
		Log:                 log,
	})

	// Initialize Plugin and Extension Subsystem
	pluginMgr := manager.NewPluginManager(log)
	if err := pluginMgr.Start(context.Background()); err != nil {
		log.Error("Failed to start plugin manager", slog.String("error", err.Error()))
	}
	pluginHandler := dochttp.NewPluginHandler(pluginMgr)

	// Initialize Enterprise Governance & Policy Engine Subsystem
	policyPAP := policyAdmin.NewPAP(container.PG.Pool)
	policyPDP := policyDecision.NewPDP()
	policyPEP := policyEnforcement.NewPEP(policyPAP, policyPDP, container.PG.Pool)
	policyHandler := policyHttp.NewPolicyHandler(policyPAP)

	// Feed the graph health score's decision_confidence and compliance_rate
	// sub-metrics from their real sources (trust engine + governance) now that
	// both exist. twinSvc is a pointer already held by the graph handler, so
	// these setters take effect there too.
	twinSvc.SetDecisionConfidenceSource(trustEngine)
	twinSvc.SetComplianceSource(policyPEP)

	// Initialize Agent Runtime Subsystem
	agentRepo := agentInfra.NewPostgresAgentRepository(container.PG.Pool)
	agentRegistry := agentApp.NewAgentRegistry()
	// Real, LLM-backed core agents — each resolves its provider per-org via the
	// registry/bindings (agentModelResolver), so an org's custom LLM routing
	// applies to agent runs and workflow steps. Search/Document ground their
	// answers in real org data via the tool retrievers.
	knowledgeTool := agentTools.NewKnowledgeSearch(container.PG)
	graphTool := agentTools.NewGraphSearch(container.PG)
	docsTool := agentTools.NewListDocuments(container.PG)
	// connectorStatusTool grounds ConnectorAgent in the real connector
	// catalog (connectorRegistry) and this org's actual connection state
	// (connectorRepo) — both already wired above for the real Connectors
	// page — instead of letting it invent advice for something that was
	// never a real, connectable integration (e.g. "connect WhatsApp").
	connectorStatusTool := agentTools.NewConnectorStatus(connectorRepo, connectorRegistry)
	agentRegistry.Register(agentAgents.NewExecutiveAgent(agentModelResolver))
	agentRegistry.Register(agentAgents.NewDocumentAgent(agentModelResolver, docsTool))
	agentRegistry.Register(agentAgents.NewSearchAgent(agentModelResolver, knowledgeTool, graphTool))
	agentRegistry.Register(agentAgents.NewComplianceAgent(agentModelResolver))
	agentRegistry.Register(agentAgents.NewConnectorAgent(agentModelResolver, connectorStatusTool))
	// ReportAgent is the first agent that produces a real file rather than
	// just text: same grounding retrievers as SearchAgent, but the drafted,
	// evidence-gated report is rendered as a downloadable .docx (docgen) and
	// persisted through the same Storage driver (local/S3) as everything else.
	agentRegistry.Register(agentAgents.NewReportAgent(agentModelResolver, storageSvc, knowledgeTool, graphTool))
	// QuizAgent is the Agent Runtime counterpart to the Review/spaced-
	// repetition feature — same evidence-gated retrieve-then-generate shape
	// as SearchAgent, for "quiz me on X right now" rather than the scheduled
	// review queue. One of the four agents personal accounts see.
	agentRegistry.Register(agentAgents.NewQuizAgent(agentModelResolver, knowledgeTool, graphTool))
	// NotificationAgent: "remind me about X on <date/time>" — schedules a
	// row notificationsScheduler fires later; available to both account
	// types (see agent_handler.go's personalAgentNames).
	agentRegistry.Register(agentAgents.NewNotificationAgent(agentModelResolver, notificationsSvc))
	// Governed agents (ADR-013): versioned definitions over these runtimes.
	// "Custom" follows a definition's instructions and may propose actions,
	// which actionpolicy then decides one by one.
	agentDefsSvc := agentDefsPkg.NewService(agentDefsPkg.NewPGRepository(container.PG.Pool), agentDefsPkg.NewPGAudit(container.PG.Pool), log)
	customAgent := agentAgents.NewCustomAgent(agentModelResolver, agentDefsSvc, agentTools.NewMemoryRecall(contextOrchestrator), knowledgeTool, graphTool)
	agentRegistry.Register(customAgent)
	// P5.1: the flagship digest workflow's named roles — real agents, real
	// data (Researcher reads the live knowledge base; Writer/Critic use the
	// LLM; Publisher feeds the digest back into the ingestion pipeline;
	// Memory records the execution into the procedural tier).
	agentRegistry.Register(agentAgents.NewDigestResearcherAgent(container.PG))
	agentRegistry.Register(agentAgents.NewDigestWriterAgent(modelProvider))
	agentRegistry.Register(agentAgents.NewDigestCriticAgent(modelProvider))
	agentRegistry.Register(agentAgents.NewDigestPublisherAgent(services.NewConnectorContentSink(ingestionSvc)))
	agentRegistry.Register(agentAgents.NewDigestMemoryAgent(memoryEngine))
	workflowEngine := agentApp.NewWorkflowEngine(agentRepo, agentRegistry, memoryEngine)
	workflowEngine.SetMeter(meterSvc)
	// Governance is mandatory: every workflow step clears the PEP before its
	// agent runs (H1.6).
	workflowEngine.SetPolicyEnforcer(policyPEP)
	// Close the learning loop (H3.1): workflow outcomes publish events the
	// MemoryEventSubscriber turns into execution memories + pattern discovery.
	workflowEngine.SetOutcomePublisher(events.NewBusOutcomePublisher(eventBus))
	// Recover workflow runs left mid-flight by a previous crash (H2.3).
	if recovered, recErr := workflowEngine.RecoverInFlightRuns(context.Background()); recErr != nil {
		log.Warn("workflow crash recovery failed", slog.Any("error", recErr))
	} else if recovered > 0 {
		log.Info("recovered in-flight workflow runs after restart", slog.Int("count", recovered))
	}
	// Real LLM strategy evaluator with the heuristic as fallback (H3.5,
	// resolving the nil evaluator the audit flagged as DEBT-6).
	reasoningEngine := reasoningApp.NewReasoningEngine(agentRepo, reasoningApp.NewLLMStrategyEvaluator(modelProvider))
	planningEngine := planningApp.NewPlanningEngine(agentRepo)
	decisionEngine := decisionApp.NewDecisionEngine(agentRepo)
	reflectionEngine := reflectionApp.NewReflectionEngine(agentRepo, memoryEngine)
	workflowEngine.SetReflectionEngine(reflectionEngine)
	// Wire projections and trigger router (ENS subscribers) after memoryEngine exists
	projections := events.NewGraphAndMemoryProjections(graphRepo, memoryEngine)
	router := events.NewTriggerRouter(container.PG.Pool, log)

	eventBus.Subscribe(events.UserActive, projections.ProjectUserActive)
	eventBus.Subscribe(events.DecisionApproved, projections.ProjectDecisionApproved)
	eventBus.Subscribe(events.WorkflowCompleted, projections.ProjectWorkflowCompleted)

	eventBus.Subscribe(events.UserActive, func(ctx context.Context, e *events.CloudEvent) error {
		router.RouteEventTriggers(ctx, e)
		return nil
	})
	agentOrch := agentApp.NewOrchestrator(agentRepo, agentRegistry, memoryEngine)
	agentDefsSvc.SetLauncher(agentOrch)
	agentOrch.SetProposalSink(agentDefsSvc)
	// Workflows run workspace agents ("agent:<id>" steps) under the same policy.
	workflowEngine.SetGovernedAgents(governedAgentsAdapter{svc: agentDefsSvc}, agentDefsSvc)
	agentDefsHandler := agentDefsPkg.NewHandler(agentDefsSvc)
	agentOrch.SetMeter(meterSvc)
	defer agentOrch.Stop() // drain the bounded worker pool on shutdown
	agentHandler := agentHttp.NewAgentHandler(agentOrch, workflowEngine, reasoningEngine, planningEngine, decisionEngine, reflectionEngine, storageSvc)

	workspaceSvc := workspacePkg.NewService(container.PG)
	workspaceHandler := workspacePkg.NewHandler(workspaceSvc)

	// Phase 3: Sensitivity-label governance — thin wiring via labels/wire.go
	labelSvc, labelEnforcer := labelsPkg.Wire(container.PG, log)
	labelsHandler := labelsPkg.NewHandler(labelSvc)
	documentHandler.SetLabelEnforcer(labelEnforcer)

	// Phase 4: Context Bridge — deliberate consented per-request cross-workspace (arch §5)
	_, bridgeHandler := bridgePkg.Wire(container.PG, workspaceSvc, labelEnforcer, memoryEngine, log)

	// Governed agents & one approval system (ADR-013): actionpolicy decides,
	// approvals gate, actions execute. Actions and workflow approval steps
	// both register as approval subjects.
	approvalSvc := approvalsPkg.NewService(approvalsPkg.NewPGRepository(container.PG.Pool), approvalsPkg.NewPGAudit(container.PG.Pool), log)
	approvalsHandler := approvalsPkg.NewHandler(approvalSvc)
	workflowEngine.SetApprovals(approvalSvc)
	approvalSvc.Handle(approvalsPkg.SubjectWorkflowStep, workflowEngine)

	// Mobile push notifications (Phase 5 remainder): optional, like every
	// other integration in this file — no Apple/Firebase credentials means
	// push stays off, not a startup failure. Reads a .p8 key file and a
	// Firebase service-account JSON file from disk rather than inlining PEM
	// or JSON content in .env (both are multi-line and awkward there).
	pushCfg := pushPkg.Config{
		APNSKeyID:    os.Getenv("APNS_KEY_ID"),
		APNSTeamID:   os.Getenv("APNS_TEAM_ID"),
		APNSBundleID: os.Getenv("APNS_BUNDLE_ID"),
		APNSSandbox:  os.Getenv("APNS_ENVIRONMENT") != "production",
		FCMProjectID: os.Getenv("FCM_PROJECT_ID"),
	}
	if path := os.Getenv("APNS_PRIVATE_KEY_PATH"); path != "" {
		if b, err := os.ReadFile(path); err == nil {
			pushCfg.APNSPrivateKeyPEM = b
		} else {
			log.Warn("push: could not read APNS_PRIVATE_KEY_PATH", "path", path, "error", err)
		}
	}
	if path := os.Getenv("FCM_SERVICE_ACCOUNT_JSON_PATH"); path != "" {
		if b, err := os.ReadFile(path); err == nil {
			pushCfg.FCMServiceAccountJSON = b
		} else {
			log.Warn("push: could not read FCM_SERVICE_ACCOUNT_JSON_PATH", "path", path, "error", err)
		}
	}
	pushSvc := pushPkg.NewService(container.PG.Pool, pushCfg, log)
	pushHandler := pushPkg.NewHandler(pushSvc)
	approvalSvc.SetNotifier(pushSvc)

	// Coin wallet (ADR-014, Phase 7 billing): Stripe for USD/global, Paystack
	// for NGN/Nigeria — Stripe doesn't reliably process Nigerian cards, which
	// is the whole reason a second rail exists (ADR-014's Nigeria addendum).
	// Both are optional: no keys means that currency's checkout is
	// unavailable, not a startup failure.
	billingSvc := billingPkg.NewService(container.PG.Pool)
	stripeProvider := billingPkg.NewStripeProvider(
		os.Getenv("STRIPE_SECRET_KEY"), os.Getenv("STRIPE_WEBHOOK_SECRET"),
		envOr("BILLING_SUCCESS_URL", "http://localhost:3000/billing?checkout=success"),
		envOr("BILLING_CANCEL_URL", "http://localhost:3000/billing?checkout=cancelled"),
	)
	paystackProvider := billingPkg.NewPaystackProvider(
		os.Getenv("PAYSTACK_SECRET_KEY"),
		envOr("PAYSTACK_CALLBACK_URL", "http://localhost:3000/billing?checkout=paystack"),
	)
	billingHandler := billingPkg.NewHandler(billingSvc, workspaceSvc, stripeProvider, paystackProvider, log)
	go billingSvc.RunAutoTopUp(workerCtx, stripeProvider, leaderElector, cluster.KeyAutoTopUp, 5*time.Minute, log)

	// Internal admin and monitoring portal (ADR-020). Its reads go through a
	// read-only database role that sees metadata and aggregates only; without
	// that role's password, production leaves the portal off rather than
	// letting it read as the API's own role.
	platformSvc := newPlatformAdmin(cfg, container.PG.Pool, credCipher, billingSvc, log)
	if platformSvc != nil {
		go platformSvc.Run(workerCtx)
	}

	// listWorkspaces feeds the per-workspace background loops (approval
	// sweeper, routines, integration maintenance).
	listWorkspaces := func(ctx context.Context) ([]uuid.UUID, error) {
		rows, err := container.PG.Pool.Query(ctx, `SELECT id FROM organizations WHERE deleted_at IS NULL`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var ids []uuid.UUID
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				return nil, err
			}
			ids = append(ids, id)
		}
		return ids, rows.Err()
	}
	go approvalSvc.RunSweeper(workerCtx, listWorkspaces, time.Minute)

	// Actions capability layer — gated write-back (vision §6.5, arch §6)
	actionsSvc, actionsHandler := actionsPkg.Wire(container.PG, workspaceSvc, labelEnforcer, approvalSvc, connectorRepo, notificationsSvc, log)
	agentDefsSvc.SetProposer(actionsSvc)

	// MCP capture drafts — the two-phase gate for knowledge a connected model
	// proposes over MCP: capture_note files a draft + an approval
	// (subject mcp_capture), and knowledge is created only by
	// capture_confirm from the same session or a member deciding the
	// approval on the web. Registered as an approval subject, so the web
	// inbox mirrors the in-chat gate (proposals/connect-ai-integration-closure.md).
	mcpCaptureSvc := mcpcapturePkg.NewService(mcpcapturePkg.NewPGRepository(container.PG.Pool),
		ingestionSvc, mcpTools.MemberRoleFromDB(container.PG.Pool), approvalSvc, log)
	approvalSvc.Handle(approvalsPkg.SubjectMcpCapture, mcpCaptureSvc)

	// Coin charging (ADR-014): every metered operation debits the wallet
	// billingSvc already backs. Each SetBilling is optional and additive —
	// nothing here changes behavior until billingSvc itself has real
	// Stripe/Paystack keys to actually sell coins with.
	answerSvc.SetBilling(billingSvc)
	searchHandler.SetBilling(billingSvc)
	voiceHandler.SetBilling(billingSvc)
	ingestionSvc.SetBilling(billingSvc)
	agentOrch.SetBilling(billingSvc)
	actionsSvc.SetBilling(billingSvc)
	authSvc.SetBilling(billingSvc) // starter coins on workspace creation (ADR-014)

	// Skills (ADR-019): versioned organizational procedures. Agents follow
	// only approved versions.
	skillsSvc := skillsPkg.NewService(skillsPkg.NewRepository(container.PG.Pool), skillsPkg.NewPGAudit(container.PG.Pool))
	// Teach Breno: demonstrations → candidate skill versions (reviewed like
	// any other draft). Video needs ffmpeg on PATH.
	var teachModel skillsPkg.Model
	if modelProvider != nil {
		teachModel = &skillsModelAdapter{provider: modelProvider}
	}
	var teachTranscriber skillsPkg.Transcriber
	if transcriber != nil && transcriber.SupportsLocalFile() {
		teachTranscriber = &skillsTranscriberAdapter{t: transcriber}
	}
	teacher := skillsPkg.NewTeacher(skillsSvc, teachModel, teachTranscriber,
		&skillsFrameAdapter{vision: extractor.NewImageVisionExtractor()}, log)
	skillsHandler := skillsPkg.NewHandler(skillsSvc, teacher)
	agentDefsSvc.SetSkills(skillsSvc)
	// Connections through self-hosted Nango (ADR-015): auth for 1,000+ APIs,
	// token refresh and the proxy. Actions prefer a workspace's Nango
	// connection over native credentials.
	var integrationsHandler *integrationsPkg.Handler
	var nangoWebhook *integrationsPkg.NangoWebhookHandler
	var mcpHandler *mcpgatewayPkg.Handler
	{
		nangoClient := nangoPkg.New(os.Getenv("NANGO_SERVER_URL"), os.Getenv("NANGO_SECRET_KEY")).WithPublicURL(os.Getenv("NANGO_PUBLIC_SERVER_URL"))
		integrationRepo := integrationsPkg.NewRepository(container.PG.Pool)
		var nangoAPI integrationsPkg.Nango
		if nangoClient != nil {
			nangoAPI = nangoClient
			actionsSvc.SetNango(integrationRepo, nangoClient)
		} else {
			log.Warn("NANGO_SERVER_URL/NANGO_SECRET_KEY unset — third-party connections through Nango are disabled")
		}
		integrationsSvc := integrationsPkg.NewService(nangoAPI, integrationRepo, integrationsPkg.NewPGAudit(container.PG.Pool))
		// Nango connections sync into knowledge through the native provider
		// that knows the API, via Nango's proxy (ADR-015 §3).
		integrationsSvc.SetSyncTrigger(connectorEngine)
		integrationsSvc.SetConnectionItems(provenanceStore)
		if nangoClient != nil {
			connectorEngine.SetProxyBinder(integrationsPkg.NewSyncBinder(integrationRepo, nangoClient))
		}
		integrationsHandler = integrationsPkg.NewHandler(integrationsSvc, func(ctx context.Context, userID, orgID uuid.UUID) (string, string, string) {
			var email, name, orgName string
			_ = container.PG.Pool.QueryRow(ctx, `SELECT COALESCE(u.email, ''), COALESCE(u.name, ''), COALESCE(o.name, '')
				FROM users u, organizations o WHERE u.id = $1 AND o.id = $2`, userID, orgID).Scan(&email, &name, &orgName)
			return email, name, orgName
		})
		// Nango tells us the moment an authorization finishes or a token
		// refresh fails, so a new connection's first sync starts immediately
		// and a broken one is marked Expired without waiting for the hourly
		// reconcile (9B).
		nangoWebhook = integrationsPkg.NewNangoWebhookHandler(log)
		nangoWebhook.SetRouting(syncQueue, connectorRepo, connectorEngine)

		// Governed MCP gateway (ADR-017): remote MCP servers for the long
		// tail of tools. Tools run only once reviewed and enabled, through
		// the same policy → approvals → audit path as every action. Private
		// and local addresses are refused unless explicitly allowed for
		// development (never in production).
		allowPrivate := os.Getenv("MCP_ALLOW_PRIVATE_NETWORKS") == "true" && cfg.App.Env != "production"
		var mcpTokens mcpgatewayPkg.Tokens
		if nangoClient != nil {
			mcpTokens = integrationsPkg.NewTokenSource(integrationRepo, nangoClient)
		}
		mcpSvc := mcpgatewayPkg.NewService(mcpgatewayPkg.NewRepository(container.PG.Pool),
			mcpgatewayPkg.NewClient(mcpgatewayPkg.Options{AllowPrivate: allowPrivate}), mcpTokens, mcpgatewayPkg.NewPGAudit(container.PG.Pool))
		actionsSvc.SetMCP(mcpSvc)
		agentDefsSvc.SetMCP(mcpSvc)
		mcpHandler = mcpgatewayPkg.NewHandler(mcpSvc)

		// Integration maintenance on the leader: reflect connections removed or
		// broken in Nango, and re-check MCP servers so a tool changed since
		// review is switched off without anyone asking. Reduced in 9B to a slow
		// safety net — the intended fast path is a Nango auth webhook — so it
		// runs hourly by default, tunable with INTEGRATIONS_RECONCILE_INTERVAL.
		go func() {
			t := time.NewTicker(envDuration("INTEGRATIONS_RECONCILE_INTERVAL", time.Hour))
			defer t.Stop()
			for {
				select {
				case <-workerCtx.Done():
					return
				case <-t.C:
				}
				leaderElector.DoIfLeader(workerCtx, cluster.KeyIntegrations, func() {
					orgs, err := listWorkspaces(workerCtx)
					if err != nil {
						log.Warn("integration maintenance: list workspaces", "error", err)
						return
					}
					integrationsSvc.ReconcileAll(workerCtx, orgs)
					for _, org := range orgs {
						mcpSvc.RefreshAll(workerCtx, org)
					}
				})
			}
		}()
	}
	// Routines (ADR-018): governed agents on a schedule. Each slot is claimed
	// once in the database; the scheduler ticks on the leader replica.
	routinesSvc := routinesPkg.NewService(routinesPkg.NewRepository(container.PG.Pool), agentDefsSvc, agentOrch, workspaceSvc,
		&pushPkg.NotifierWithPush{Inner: routinesPkg.NewPGNotifier(container.PG.Pool), Push: pushSvc}, routinesPkg.NewPGAudit(container.PG.Pool), log)
	routinesHandler := routinesPkg.NewHandler(routinesSvc)
	// Routines may fire workflow templates on a schedule (the digest
	// trigger): the engine resolves the template's published version and
	// the HumanApproval node in it still gates publication.
	routinesSvc.SetWorkflows(workflowEngine)
	go routinesSvc.RunScheduler(workerCtx, listWorkspaces, leaderElector, cluster.KeyRoutines, 30*time.Second)

	// Settings → Security (087): retention + legal hold, two-factor sign-in,
	// sessions, workspace deletion. The sweep applies retention and purges
	// workspaces past their restore window.
	securitySvc := workspacesecurityPkg.NewService(container.PG.Pool, credCipher, log)
	// What a workspace purge has to reach beyond its own rows: the files it
	// stored, its projection in Neo4j, its cached keys, and the owner who gets
	// the receipt.
	purgeDeps := workspacesecurityPkg.PurgeDeps{
		Files:  storageSvc,
		Keys:   container.Redis,
		Mailer: receiptMailer,
	}
	if gp, ok := graphRepo.(workspacesecurityPkg.GraphPurger); ok && container.Neo4j != nil {
		purgeDeps.Graph = gp
	}
	securitySvc.SetPurgeDeps(purgeDeps)
	// Sandbox demo links (107): each visitor gets a disposable workspace that is
	// seeded through this API's own upload endpoint and erased by the purge above.
	demoSeedBase := "http://127.0.0.1:" + envOr("APP_PORT", "8080")
	demoAccessSvc.SetSandboxDeps(
		func(ctx context.Context, _ uuid.UUID, token string) error {
			_, err := demoseed.Seed(ctx, nil, demoSeedBase, token)
			return err
		},
		securitySvc.PurgeNow,
	)
	authSvc.SetLogoutHook(func(ctx context.Context, userID uuid.UUID) {
		wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
		defer cancel()
		if err := demoAccessSvc.WipeUserSandbox(wctx, userID); err != nil {
			log.Warn("demo sandbox: could not erase on logout", "user_id", userID, "error", err)
		}
	})
	go demoAccessSvc.RunSandboxSweeper(workerCtx, 10*time.Minute)
	// Account deletion takes the person's private items through the same item
	// purge the trash uses, and anonymises the account rather than deleting it.
	securitySvc.SetAccountDeps(workspacesecurityPkg.AccountDeps{
		Items: lifecycleSvc,
		Erase: complianceSvc,
	})
	authSvc.SetMFA(securitySvc)
	securityHandler := workspacesecurityPkg.NewHandler(securitySvc)

	// Artifacts (087): pages agents publish through the governed
	// "breno:artifact_publish" tool; private until shared.
	artifactsSvc := artifactsPkg.NewService(container.PG.Pool)
	artifactsHandler := artifactsPkg.NewHandler(artifactsSvc)
	actionsSvc.RegisterExecutor(artifactsPkg.ConnectorKey, artifactsPkg.NewExecutor(artifactsSvc, workspaceSvc))

	// Brand profiles (087): extracted from a website or set by hand; the
	// default profile is context for every governed agent run.
	brandExtractor := brandsPkg.NewExtractor(agentModelResolver)
	brandExtractor.SetBilling(billingSvc)
	brandsSvc := brandsPkg.NewService(container.PG.Pool, brandExtractor)
	brandsHandler := brandsPkg.NewHandler(brandsSvc)
	customAgent.AddConsultant(brandsSvc)

	// Business brains (087): OpenAI-compatible experts selected agents consult.
	brainsSvc := businessbrainPkg.NewService(container.PG.Pool, credCipher, log)
	brainsHandler := businessbrainPkg.NewHandler(brainsSvc)
	customAgent.AddConsultant(brainsSvc)
	go securitySvc.Run(workerCtx, leaderElector, cluster.KeySecuritySweep, 6*time.Hour)

	// Knowledge exports (Phase 7A). The workers need no leader — jobs are
	// claimed with SKIP LOCKED under a lease, so every replica may run a
	// pool. The sweeper is a singleton: it reaps lapsed leases and deletes
	// archives past their download window.
	go portabilitySvc.RunExportWorkers(workerCtx, 2, log)
	go leaderElector.DoIfLeader(workerCtx, cluster.KeyExportSweep, func() {
		portabilitySvc.RunExportSweeper(workerCtx, time.Hour, log)
	})

	// Knowledge imports (Phase 7B). Same shape: every replica may claim an
	// import, and one replica sweeps. Imports get fewer workers than exports
	// because each one drives the full ingestion pipeline, which is the
	// heaviest thing this service does — the point is to bound it, not to
	// finish fast.
	go importSvc.RunImportWorkers(workerCtx, 2, log)
	go leaderElector.DoIfLeader(workerCtx, cluster.KeyImportSweep, func() {
		importSvc.RunImportSweeper(workerCtx, time.Hour, log)
	})

	if modelProvider != nil {
		actionsSvc.SetDraftService(actionsPkg.NewDraftService(&actionsModelProviderAdapter{provider: modelProvider}))
	}

	// Attention engine: how loudly to surface captured events (never an
	// authorization decision).
	attentionEngine := attentionPkg.Wire(attentionPkg.Config{
		PG:            container.PG,
		Log:           log,
		Notifications: notificationsSvc,
	}, workspaceSvc)
	attentionHandler := attentionPkg.NewHandler(attentionEngine, workspaceSvc)

	attentionSubscriber := attentionPkg.NewSubscriber(attentionEngine, eventBus, workspaceSvc, log)
	attentionSubscriber.Start(context.Background())

	// Phase 5: Commitment Memory — stored inside memory_records, no new table (vision §6.4)
	docArtifactFinder := commitmentPkg.NewDocArtifactFinder(&docRepoSummaryAdapter{repo: repos.DocRepo})
	commitmentHandler := commitmentPkg.Wire(memoryEngine, workspaceSvc, docArtifactFinder)

	// P2 Personal Assistant: Calendar, Reminders direct CRUD, Proactive Obligations Daemon, Daily Briefing
	calendarSvc := calendarApp.NewService(container.PG)
	calendarHandler := dochttp.NewCalendarHandler(calendarSvc)
	reminderHandler := dochttp.NewReminderHandler(notificationsSvc)

	obligationDaemon := notificationsApp.NewObligationDaemon(container.PG, log)
	obligationDaemon.Start()
	defer obligationDaemon.Stop()

	briefingSvc := assistantApp.NewBriefingService(container.PG, calendarSvc, memoryEngine, docArtifactFinder, modelProvider)
	briefingHandler := dochttp.NewBriefingHandler(briefingSvc)

	// MCP tools (M4): search/fetch/list/sources (read), ask, export and
	// capture (write) — all through the shared read rule, all real data.
	// search/fetch/list are free; ask debits coins in the answer service;
	// captures go through ingestion/capture and their billing.
	knowledgeReader := knowledgeapi.New(container.PG, queryAnalyzer, hybridRetriever, rankingSvc, frontendURL)
	mcpDeps := mcpTools.KnowledgeDeps{
		Knowledge:   knowledgeReader,
		Analysis:    repos.AIAnalysisRepo,
		Answer:      answerSvc,
		Portability: portabilitySvc,
		Access:      readAccess,
		Audit:       auditSvc,
		Billing:     billingSvc,
		Capture: &mcpTools.Capture{
			Links:  captureSvc,
			Role:   mcpTools.MemberRoleFromDB(container.PG.Pool),
			Drafts: mcpCaptureSvc,
		},
		Log: log,
	}
	mcpTools.RegisterKnowledgeTools(mcpReg, mcpDeps)
	mcpTools.RegisterCompanyTools(mcpReg, mcpTools.CompanyDeps{
		Reader: mcpTools.NewPGCompanyReader(container.PG.Pool),
		Log:    log,
	})
	harnessStore := harnessPkg.NewPGStore(container.PG.Pool)
	harnessSvc := harnessPkg.NewService(harnessStore, approvalSvc, harnessStore, log)
	approvalSvc.Handle(approvalsPkg.SubjectHarnessSession, harnessSvc)
	var harnessLauncher harnessPkg.Adapter
	if opencodeURL := strings.TrimRight(os.Getenv("OPENCODE_URL"), "/"); opencodeURL != "" {
		if !strings.HasSuffix(opencodeURL, "/api") {
			opencodeURL += "/api"
		}
		client := harnessOpc.NewClient(opencodeURL)
		client.Password = os.Getenv("OPENCODE_PASSWORD")
		if user := os.Getenv("OPENCODE_USERNAME"); user != "" {
			client.Username = user
		}
		harnessLauncher = harnessOpc.NewAdapter(client, harnessStore, log)
		log.Info("harness: OpenCode coding adapter configured", "url", opencodeURL)
	} else {
		log.Warn("OPENCODE_URL not set — the coding employee launch endpoint will return 503")
	}
	harnessHandler := dochttp.NewHarnessHandler(harnessStore, harnessLauncher, log)
	mcpTools.RegisterHarnessTools(mcpReg, mcpTools.HarnessDeps{Service: harnessSvc, Log: log})
	mcpTools.RegisterPrompts(mcpReg)
	mcpSrv.SetResources(mcpTools.DocumentResources{Deps: mcpDeps})

	// Start the connector sync scheduler and workers (stopped on shutdown,
	// handing running jobs' leases back).
	syncWorkers.Start(workerCtx)
	connectorScheduler.Start(workerCtx)
	defer connectorScheduler.Stop()

	// One-time, idempotent re-link of connector items synced before
	// provenance (091) to their connection, where that is unambiguous.
	go leaderElector.DoIfLeader(workerCtx, cluster.KeyLegacyRelink, func() {
		connInfra.RelinkLegacyItems(workerCtx, container.PG.Pool, integrationsPkg.NativeSyncProviders(), log)
	})

	// Start GDS nightly cache task
	go func() {
		log.Info("Starting GDS Metrics caching task daemon")
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()

		// Run immediately on boot to seed the postgres cache
		cacheGDSForAllOrgs(context.Background(), container.PG.Pool, twinSvc, log)

		for {
			select {
			case <-workerCtx.Done():
				return
			case <-ticker.C:
				cacheGDSForAllOrgs(context.Background(), container.PG.Pool, twinSvc, log)
			}
		}
	}()

	// Ingestion backlog sampler (10E): processing_jobs is the work queue the
	// AI pipeline claims from (migration 089) and, deliberately, is not under
	// RLS — so one unprivileged aggregate answers "how much captured knowledge
	// is still waiting to be indexed" for the whole deployment. The gauge is
	// the leading indicator behind the ingestion-freshness SLO; every replica
	// sampling the same table just writes the same numbers.
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			sampleIngestionBacklog(workerCtx, container.PG.Pool, log)
			select {
			case <-workerCtx.Done():
				return
			case <-ticker.C:
			}
		}
	}()

	// 13. Setup Routing Pipeline
	r := chi.NewRouter()

	// 14. Register Middleware in Explicit Order
	r.Use(middleware.RequestID)
	// Server span for every inbound request (10E) — outermost so the whole
	// request, including the metrics/logging wrappers below, joins one trace.
	r.Use(middleware.Tracing)
	r.Use(metrics.HTTPMiddleware)
	r.Use(middleware.CORS)
	r.Use(middleware.SecurityHeaders)
	r.Use(middleware.RequestLogger)
	r.Use(middleware.Recovery)
	// Answers make several model calls (generate, critic, grounding audit),
	// which routinely approach 30s; they get a longer budget than CRUD.
	r.Use(middleware.TimeoutByPath(30*time.Second, 90*time.Second, "/api/v1/search/ask", "/api/v1/skills/teach",
		// MCP tools/call may run a full answer (ask_knowledge).
		"/api/v1/mcp/external", "/mcp",
		// Uploads may transcribe audio or OCR a scanned PDF synchronously.
		"/api/v1/documents/upload", "/api/v1/browsing/capture"))
	r.Use(middleware.ContentJSON)

	// OAuth 2.1 authorization server for remote MCP clients (Claude.ai /
	// Claude Desktop custom connectors, ChatGPT connectors) — MCP authorization
	// spec 2025-06-18. Served at the API root, not under /api/v1: the issuer is
	// API_BASE_URL and the protected resource is API_BASE_URL/mcp. The
	// metadata is public; register/authorize/token/revoke are pre-auth
	// surfaces, so each is IP-limited like login (registration hardest).
	// Access tokens are ordinary sirmx_mcp_* rows, so the MCP transport's
	// token verification applies unchanged.
	oauthSvc := platform.NewOAuthService(container.PG, platform.NewOAuthConfig(apiBaseURL, frontendURL))
	oauthHandler := dochttp.NewOAuthHandler(oauthSvc)
	r.Get("/.well-known/oauth-protected-resource", oauthHandler.ProtectedResourceMetadata)
	r.Get("/.well-known/oauth-protected-resource"+oauthSvc.Config().ResourcePath(), oauthHandler.ProtectedResourceMetadata)
	r.Get("/.well-known/oauth-authorization-server", oauthHandler.AuthorizationServerMetadata)
	// Unauthenticated MCP discovery for external registries: the live
	// protocol versions, both MCP endpoints, the auth methods and the
	// registered tool/prompt/resource names.
	r.Get("/.well-known/mcp", dochttp.NewMCPDiscoveryHandler(apiBaseURL, oauthSvc.Config().Resource, mcpReg, mcpTools.ResourceTemplates).ServeHTTP)
	r.Route("/oauth", func(r chi.Router) {
		r.With(rateLimiter.LimitAuth(20, time.Hour)).Post("/register", oauthHandler.Register)
		r.With(rateLimiter.LimitAuth(60, time.Minute)).Get("/authorize", oauthHandler.Authorize)
		r.With(rateLimiter.LimitAuth(60, time.Minute)).Post("/token", oauthHandler.Token)
		r.With(rateLimiter.LimitAuth(60, time.Minute)).Post("/revoke", oauthHandler.Revoke)
	})

	// MCP endpoint at the API root — the protected resource the OAuth
	// metadata advertises (<API_BASE_URL>/mcp). Same handler as
	// /api/v1/mcp/external; token-authenticated, so outside the session
	// middleware and IP-limited like the other pre-auth surfaces.
	r.Group(func(r chi.Router) {
		r.Use(rateLimiter.LimitAuth(120, time.Minute))
		r.Handle("/mcp", mcpHTTP)
	})

	// 15. Register Router Modules (grouped under /api/v1)
	r.Route("/api/v1", func(r chi.Router) {
		// Health
		healthHandler := health.NewHealthHandler(
			cfg.Build.Version, cfg.Build.GitCommit,
			cfg.Build.BuildTime, cfg.App.Env,
			cfg.Build.Service,
			container.PG, container.Neo4j, container.Redis,
		)
		r.Method("GET", "/health/live", healthHandler)
		r.Method("GET", "/health/ready", healthHandler)

		// Prometheus scrape endpoint — private-network only, keep off ingress
		r.Method("GET", "/metrics", metrics.Handler())

		// The portal and the website's contact form. Both are outside the tenant
		// session middleware: administrators have their own sessions (platformadmin),
		// and the contact form is public and rate-limited.
		// "Ask Breno": answers questions about the product from its own documentation.
		// Public and rate-limited per address, with a daily budget so it cannot run up
		// the model bill; it sees no workspace data. The administrator copy (the same
		// service, plus the portal's own guide) sits behind the portal's session.
		var askSvc *askbreno.Service
		if svc, err := askbreno.New(askModel(modelProvider), askDailyCap()); err != nil {
			log.Error("Ask Breno knowledge failed to load", slog.Any("error", err))
		} else {
			askSvc = svc
			r.With(rateLimiter.LimitAuth(30, time.Hour)).Method("POST", "/public/ask-breno", askSvc.Handler(askbreno.Public))
		}
		if platformSvc != nil {
			platformSvc.Health = healthHandler
			pah := platformadminPkg.NewHandler(platformSvc, rateLimiter.LimitAuth(20, 10*time.Minute))
			if askSvc != nil {
				pah.SetAsker(askSvc.Handler(askbreno.Admin))
			}
			r.Route("/platform-admin", pah.Routes)
			r.With(rateLimiter.LimitAuth(5, time.Hour)).Post("/contact", pah.PublicContact)
		}
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Use(authMiddleware.RequirePermission("system", "manage"))
			r.Method("GET", "/health/deep", healthHandler)
		})

		// Public quiz-taking ("Share Challenge") — no auth: the unguessable share
		// token in migration 055 is the entire access control. Rate-limited like
		// the pre-auth routes so a token can't be brute-forced or scraped.
		r.Group(func(r chi.Router) {
			r.Use(rateLimiter.LimitAuth(30, time.Minute))
			r.Get("/quiz/shared/{token}", quizHandler.GetSharedQuiz)
			r.Get("/documents/shared/{token}", documentHandler.GetSharedDocument)
			r.Get("/artifacts/shared/{token}", artifactsHandler.Shared)
		})

		// Auth endpoints — IP-limited pre-auth to block credential brute force
		r.Route("/auth", func(r chi.Router) {
			r.Group(func(r chi.Router) {
				r.Use(rateLimiter.LimitAuth(10, time.Minute))
				r.Post("/login", authHandler.Login)
				r.Post("/mfa/verify", authHandler.VerifyMFA)
				r.Post("/demo-access", demoAccessHandler.Redeem)
				r.Post("/register", authHandler.Register)
				r.Post("/forgot-password", authHandler.ForgotPassword)
				r.Post("/reset-password", authHandler.ResetPassword)
				r.Post("/refresh", authHandler.Refresh)
				r.Post("/oidc/login", authHandler.LoginOIDC)
				r.Get("/oidc/config", authHandler.OIDCConfig)
				r.Post("/verify-email", authHandler.VerifyEmail)
				r.Post("/google/login", authHandler.GoogleLogin)
				r.Get("/google/config", authHandler.GoogleConfig)
				r.Post("/github/login", authHandler.GitHubLogin)
				r.Get("/github/config", authHandler.GitHubConfig)
			})
			r.Group(func(r chi.Router) {
				r.Use(authMiddleware.Authenticate)
				r.Post("/logout", authHandler.Logout)
				r.Post("/resend-verification", authHandler.ResendVerification)
				// Switching orgs re-mints the session; any authenticated member may.
				r.With(auditMw.For("session")).Post("/switch-org", authHandler.SwitchOrganization)
			})
		})

		// Organizations the caller belongs to: list + create-and-switch-into.
		// Any authenticated user (personal included — this is their upgrade path).
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Use(auditMw.For("organization"))
			r.Route("/organizations", func(r chi.Router) {
				r.Get("/", authHandler.ListOrganizations)
				r.Post("/", authHandler.CreateOrganization)
				// Invitation management is org-admin only (users RBAC). List is
				// read; create/approve/revoke are writes.
				r.With(authMiddleware.RequirePermission("users", "read")).
					Get("/invitations", invitationHandler.ListInvitations)
				r.Group(func(r chi.Router) {
					r.Use(authMiddleware.RequirePermission("users", "write"))
					r.Post("/invitations", invitationHandler.CreateInvitation)
					r.Post("/invitations/{id}/approve", invitationHandler.ApproveRequest)
					r.Delete("/invitations/{id}", invitationHandler.RevokeInvitation)
				})
			})
		})

		// Workspaces — vocabulary alias over organizations (arch §7.3).
		// Frontend uses /workspaces going forward; /organizations remains compat.
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Use(auditMw.For("organization"))
			r.Route("/workspaces", func(r chi.Router) {
				r.Get("/", workspaceHandler.ListWorkspaces)
				r.Get("/{id}", workspaceHandler.GetWorkspace)
			})
		})

		// Attention & Autonomy Engine (Phase 2) — reuse capture flow, not new product surface.
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Route("/attention", func(r chi.Router) {
				attentionHandler.RegisterRoutes(r)
			})
		})

		// Sensitivity labels (Phase 3) — extends RBAC, does not replace it (arch §9).
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Route("/labels", func(r chi.Router) {
				labelsHandler.RegisterRoutes(r, authMiddleware.RequirePermission("governance", "manage"))
			})
		})

		// Context Bridge (Phase 4) — deliberate consented per-request (arch §5, §9)
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Use(auditMw.For("context_bridge"))
			r.Route("/context-bridge", func(r chi.Router) {
				bridgeHandler.RegisterRoutes(r)
			})
		})

		// Actions capability layer (Phase 6) — gated write-back (vision §6.5, arch §6, ladder 0-3)
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Use(auditMw.For("action"))
			r.Route("/skills", func(r chi.Router) {
				skillsHandler.RegisterRoutes(r)
			})
			r.Route("/routines", func(r chi.Router) {
				routinesHandler.RegisterRoutes(r)
			})
			r.Route("/approvals", func(r chi.Router) {
				approvalsHandler.RegisterRoutes(r)
			})
			r.Route("/integrations", func(r chi.Router) {
				integrationsHandler.RegisterRoutes(r)
				r.Route("/mcp", func(r chi.Router) {
					mcpHandler.RegisterRoutes(r)
				})
			})
			r.Route("/actions", func(r chi.Router) {
				actionsHandler.RegisterRoutes(r)
			})
		})

		// Commitment Memory (Phase 5) — stored inside memory_records (vision §6.4)
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Route("/commitments", func(r chi.Router) {
				commitmentHandler.RegisterRoutes(r)
			})
		})

		// Device registry for mobile push (Phase 5 remainder) — the token
		// belongs to whoever is signed in, not a workspace.
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Route("/devices", func(r chi.Router) {
				pushHandler.RegisterRoutes(r)
			})
		})

		// Workspace surfaces (087): security settings, …
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Use(auditMw.For("security"))
			r.Route("/security", securityHandler.RegisterRoutes)
			r.Route("/artifacts", artifactsHandler.RegisterRoutes)
			r.Route("/brands", brandsHandler.RegisterRoutes)
			r.Route("/business-brains", brainsHandler.RegisterRoutes)
			r.Route("/ai-accounts", aiAccountsHandler.RegisterRoutes)
			r.Route("/requests", requestsPkg.NewHandler(requestsPkg.NewService(container.PG.Pool)).RegisterRoutes)
			r.Route("/team", teamPkg.NewHandler().RegisterRoutes)
		})

		// Coin wallet (ADR-014, Phase 7 billing).
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Route("/billing", func(r chi.Router) {
				billingHandler.RegisterRoutes(r)
			})
		})

		// Invitation acceptance by token — any authenticated user. The token, not
		// the session's org, identifies the target org (accepting/joining is
		// inherently cross-org), so these are not org-scoped by the session.
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Use(auditMw.For("invitation"))
			r.Route("/invitations", func(r chi.Router) {
				r.Get("/{token}", invitationHandler.PreviewInvitation)
				r.Post("/{token}/accept", invitationHandler.AcceptInvitation)
				r.Post("/{token}/request", invitationHandler.RequestToJoin)
			})
		})

		// Knowledge portability — export the org's knowledge to a bundle, import a
		// bundle back, or share documents into another org the caller belongs to.
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Use(auditMw.For("knowledge"))
			r.Route("/knowledge", func(r chi.Router) {
				r.Get("/overview", dochttp.NewOverviewHandler(knowledgeReader, readAccess).Get)
				portabilityHandler.RegisterRoutes(r)
			})
		})

		// Meeting minutes — create from a transcript or an audio upload, list,
		// read, and tick off action items.
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Use(auditMw.For("meeting"))
			r.Route("/meetings", func(r chi.Router) {
				r.Get("/", meetingHandler.ListMeetings)
				r.Post("/", meetingHandler.CreateMeeting)
				r.Get("/zoom-status", zoomWebhookHandler.Status)
				r.Get("/prep", meetingHandler.GetMeetingPrep)
				r.Get("/{id}", meetingHandler.GetMeeting)
				r.Post("/{id}/analysis", meetingHandler.StartAnalysis)
				r.Get("/{id}/analysis", meetingHandler.GetAnalysis)
				r.Get("/{id}/analysis/export.csv", meetingHandler.ExportAnalysisCSV)
				r.Patch("/{id}/action-items/{itemID}", meetingHandler.UpdateActionItem)
			})
		})

		// WhatsApp account linking (PE Phase G) — authenticated: request a
		// code, check whether the org's number is verified yet.
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Route("/whatsapp", func(r chi.Router) {
				r.Post("/link", whatsappLinkHandler.RequestLink)
				r.Get("/link", whatsappLinkHandler.Status)
			})
		})

		// In-app notifications inbox — available to every account type, org
		// and personal alike (scoped to the requesting user, not anything
		// organization-specific).
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Route("/notifications", func(r chi.Router) {
				r.Get("/", notificationHandler.List)
				r.Post("/{id}/read", notificationHandler.MarkRead)
				r.Post("/read-all", notificationHandler.MarkAllRead)
			})
		})

		// Push-to-talk voice notes for the mobile apps: audio in, text out.
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Use(rateLimiter.Limit)
			r.Route("/voice", func(r chi.Router) {
				r.Post("/transcribe", voiceHandler.Transcribe)
			})
			r.Route("/photo", func(r chi.Router) {
				r.Post("/describe", photoHandler.Describe)
			})
		})

		// Reminders direct CRUD
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Route("/reminders", func(r chi.Router) {
				r.Post("/", reminderHandler.Create)
				r.Get("/pending", reminderHandler.ListPending)
				r.Delete("/{id}", reminderHandler.Cancel)
				r.Patch("/{id}", reminderHandler.Reschedule)
			})
		})

		// P2 Calendar & Events API
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Route("/calendar", func(r chi.Router) {
				r.Get("/events/today", calendarHandler.ListToday)
				r.Get("/events", calendarHandler.ListRange)
				r.Post("/events", calendarHandler.Create)
				r.Get("/events/{id}", calendarHandler.Get)
				r.Delete("/events/{id}", calendarHandler.Delete)
			})
		})

		// P2 Assistant Daily Briefing
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Route("/assistant/briefing", func(r chi.Router) {
				r.Get("/today", briefingHandler.GetToday)
				r.Post("/refresh", briefingHandler.Refresh)
			})
		})

		// SCIM 2.0 provisioning — authenticated, admin-only, org-scoped.
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Use(rateLimiter.Limit)
			r.Use(authMiddleware.RequirePermission("users", "write"))
			r.Route("/scim/v2", func(r chi.Router) {
				scimHandler.RegisterRoutes(r)
			})
		})

		// Current-user profile — any authenticated user, no admin permission.
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Get("/me", adminHandler.GetMe)
			r.Put("/me", adminHandler.UpdateMe)
			r.Post("/me/onboarding-complete", adminHandler.CompleteOnboarding)
			r.Post("/me/card-tour-complete", adminHandler.CompleteCardTour)
			// "Download my data": the caller's own knowledge plus their account
			// data, as an async job they poll and download from /knowledge/exports
			// like any other. Only the creation is a /me route — reading the job
			// back is the same endpoint the export list already is.
			r.With(auditMw.For("knowledge")).Post("/me/data-export", portabilityHandler.DataExport)
			// Deleting the account is self-service and terminal: it takes a
			// typed email (and a second factor, when one is set) and erases
			// everything that is the person's, leaving the workspaces they
			// were in with their knowledge intact and unattributed.
			r.Get("/me/deletion", securityHandler.AccountDeletionPreview)
			r.With(auditMw.For("account")).Delete("/me", securityHandler.DeleteAccount)
		})

		// Memory Engine
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Route("/intelligence/memory", func(r chi.Router) {
				memoryHandler.RegisterRoutes(r)
			})
		})

		// MCP server — authenticated so tool execution runs as the caller's
		// real tenant/user (the transport reads identity from the request
		// context), never an anonymous hardcoded org.
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Route("/mcp", func(r chi.Router) {
				mcpSSETransport.RegisterRoutes(r)
				// External-access token management (session-authenticated: the
				// owner mints/revokes tokens from the app, not with a token).
				// Audited: minting/revoking external credentials is sensitive.
				r.Get("/tokens", mcpTokenHandler.ListTokens)
				r.With(auditMw.For("mcp_token")).Post("/tokens", mcpTokenHandler.CreateToken)
				r.With(auditMw.For("mcp_token")).Delete("/tokens/{id}", mcpTokenHandler.RevokeToken)
			})
		})

		// The external MCP endpoint authenticates with its own bearer tokens
		// (sirmx_mcp_*), so it deliberately sits OUTSIDE the session middleware.
		// It gets the IP-based limiter (the same one guarding login), NOT the
		// identity-based Limit — there is no session identity here, so Limit would
		// no-op. This is the unauthenticated-until-verified surface, so it must be
		// throttled to deny a free channel for token guessing or abuse.
		r.Group(func(r chi.Router) {
			r.Use(rateLimiter.LimitAuth(120, time.Minute))
			r.Post("/mcp/external", mcpHTTP.HandlePost)
			r.Get("/mcp/external", mcpHTTP.HandleGet)
			r.Delete("/mcp/external", mcpHTTP.HandleDelete)
		})

		// OAuth consent + authorized-apps management (session-authenticated;
		// the web BFF calls these with the user's session). Approving issues a
		// one-time code; both decisions and grant revocations are audited by
		// the OAuth service itself.
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Route("/oauth", func(r chi.Router) {
				r.Get("/consent", oauthHandler.GetConsent)
				r.Post("/consent", oauthHandler.DecideConsent)
				r.Get("/grants", oauthHandler.ListGrants)
				r.Delete("/grants/{id}", oauthHandler.RevokeGrant)
			})
		})

		// Augmented Browsing (PE audit items 5-6): the browser extension
		// authenticates with the same sirmx_mcp_* token model as the MCP
		// endpoint above (not the session JWT — a browser extension is a
		// separate, less-trusted client), so it sits outside the session
		// middleware the same way. Gated off per-org by the
		// augmented_browsing feature flag until a privacy policy is
		// published (BrowsingHandler.Match).
		r.Group(func(r chi.Router) {
			r.Use(rateLimiter.LimitAuth(120, time.Minute))
			r.Use(dochttp.RequireExtensionToken(dochttp.NewMCPBrowsingVerifier(mcpTokenSvc)))
			r.Post("/browsing/match", browsingHandler.Match)
			r.Post("/browsing/capture", browsingHandler.Capture)
		})

		// Agent Runtime
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			// Governed agent definitions (ADR-013).
			r.Route("/agents/definitions", func(r chi.Router) {
				agentDefsHandler.RegisterRoutes(r)
			})
			r.Route("/agents", func(r chi.Router) {
				agentHandler.RegisterRoutes(r)
			})
			// Employee sessions (C0): launch, inspect, stream, cancel.
			r.Route("/harness/sessions", func(r chi.Router) {
				r.Use(rateLimiter.Limit)
				harnessHandler.RegisterRoutes(r)
			})
		})

		// Plugins Subsystem — installing/enabling code is a privileged admin
		// operation; require authentication and system:manage.
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Use(rateLimiter.Limit)
			r.Use(authMiddleware.RequirePermission("system", "manage"))
			r.Route("/plugins", func(r chi.Router) {
				pluginHandler.RegisterRoutes(r)
			})
		})

		// Governance Subsystem — the policy control plane must not be
		// editable anonymously; require authentication and system:manage.
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Use(rateLimiter.Limit)
			r.Use(authMiddleware.RequirePermission("governance", "manage"))
			r.Route("/governance/policies", func(r chi.Router) {
				policyHandler.RegisterRoutes(r)
			})
		})

		r.Get("/openapi.json", apidocs.Handler())

		// Business routes — all tenant-scoped, all require authentication.
		// Idempotency replays retried POSTs carrying an Idempotency-Key (H4.3).
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Use(rateLimiter.Limit)
			r.Use(idempotency.Middleware)

			// Documents, quiz, hygiene, spaces, collections, processing —
			// with their permission guards (see dochttp.KnowledgeRoutes).
			dochttp.KnowledgeRoutes{
				Documents:    documentHandler,
				Capture:      captureHandler,
				Processing:   processingHandler,
				Quiz:         quizHandler,
				Spaces:       spacesHandler,
				Collections:  collectionsHandler,
				Hygiene:      hygieneHandler,
				UploadLimits: uploadLimitsHandler,
				Manage:       middleware.RequireManager,
			}.Mount(r)
		})

		// Graph, Search, Events — authenticated, rate-limited
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Use(rateLimiter.Limit)

			// Graph — Knowledge Graph Exploration APIs
			r.Route("/graph", func(r chi.Router) {
				graphHandler.RegisterRoutes(r, middleware.RequireManager)
				r.Get("/decisions/summary", decisionsHandler.Summary)
			})

			// Search — Semantic Search & RAG Retrieval
			r.Route("/search", func(r chi.Router) {
				searchHandler.RegisterRoutes(r)
			})

			// Usage metering export (H5.4)
			r.Get("/usage", usageHandler.GetUsage)
			// Per-member breakdown names individual teammates' usage, unlike
			// the org-aggregate endpoint above — restrict it the same way
			// the other new admin-only surfaces in this batch are (settings
			// read), rather than leaving it open to any authenticated member.
			r.Group(func(r chi.Router) {
				r.Use(authMiddleware.RequirePermission("settings", "read"))
				r.Get("/usage/users", usageHandler.GetUsageByUser)
			})

			// Trust Layer & AI Observability
			r.Route("/trust", func(r chi.Router) {
				r.Get("/entity/{id}", trustHandler.GetEntityScore)
				r.Get("/conflicts", trustHandler.GetConflicts)
				r.Get("/provenance/{id}", trustHandler.GetProvenance)
				r.Get("/reasoning/{id}", trustHandler.GetReasoning)
				r.Get("/explain/{id}", trustHandler.GetExplain)
				r.Get("/alerts", trustHandler.GetAlerts)
				r.Post("/conflicts/{id}/resolve", trustHandler.ResolveConflict)
				r.Post("/comments", trustHandler.AddComment)
				r.Get("/comments", trustHandler.ListComments)
				r.Get("/metrics", trustHandler.GetMetrics)
			})

			// Events — Event-Driven Enterprise Nervous System (ENS)
			r.Route("/events", func(r chi.Router) {
				r.Get("/stream", eventHandler.ServeHTTPStream)
				r.Get("/replay", eventHandler.GetReplay)
				r.Post("/publish", eventHandler.PostPublish)
				r.Get("/trace/{correlation_id}", eventHandler.GetTrace)
				r.Get("/dlq", eventHandler.GetDLQ)
				r.Get("/triggers", eventHandler.GetTriggers)
				r.Post("/triggers", eventHandler.PostTrigger)
			})
		})

		// Protected administration endpoints
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Use(rateLimiter.Limit)

			r.Route("/users", func(r chi.Router) {
				r.Use(authMiddleware.RequirePermission("users", "read"))
				r.Get("/", adminHandler.ListUsers)
				r.Group(func(r chi.Router) {
					r.Use(authMiddleware.RequirePermission("users", "write"))
					r.Post("/", adminHandler.InviteUser)
					r.Patch("/{id}", adminHandler.UpdateUserRole)
					r.Delete("/{id}", adminHandler.DeleteUser)
					r.Post("/{id}/transfer-ownership", adminHandler.TransferOwnership)
				})
			})

			r.Route("/providers", func(r chi.Router) {
				r.Use(authMiddleware.RequirePermission("providers", "read"))
				r.Get("/", adminHandler.ListProviders)
				r.Get("/bindings", adminHandler.ListBindings)
				r.Group(func(r chi.Router) {
					r.Use(authMiddleware.RequirePermission("providers", "write"))
					r.Patch("/", adminHandler.UpdateProvider)
					r.Post("/", adminHandler.UpdateProvider)
					r.Delete("/{name}", adminHandler.DeleteProvider)
					r.Post("/{name}/test", adminHandler.TestProvider)
					r.Post("/test", adminHandler.TestProvider)
					r.Put("/bindings", adminHandler.SetBinding)
				})
			})

			r.Route("/settings", func(r chi.Router) {
				r.Use(authMiddleware.RequirePermission("settings", "read"))
				r.Get("/", adminHandler.GetSettings)
				r.Get("/ai", adminHandler.GetAIConfig)
				r.Get("/zoom", zoomWebhookHandler.GetAccount)
				r.Group(func(r chi.Router) {
					r.Use(authMiddleware.RequirePermission("settings", "write"))
					r.Patch("/", adminHandler.UpdateSettings)
					r.Put("/zoom", zoomWebhookHandler.SetAccount)
					r.Put("/ai", adminHandler.UpdateAIConfig)
					r.Post("/ai/test", adminHandler.TestAIConnection)
				})
			})

			r.Route("/audit", func(r chi.Router) {
				r.Use(authMiddleware.RequirePermission("audit", "read"))
				r.Get("/", adminHandler.ListAuditLogs)
				r.Get("/export", adminHandler.ExportAuditLogs)
			})

			// Compliance — GDPR DSR + audit export (H5.5), admin-gated.
			r.Route("/compliance", func(r chi.Router) {
				r.Use(authMiddleware.RequirePermission("users", "write"))
				r.Get("/users/{id}/export", complianceHandler.ExportUser)
				r.Delete("/users/{id}", complianceHandler.EraseUser)
				r.Get("/audit-export", complianceHandler.ExportAuditLogs)
			})

			// API Keys — admin-level visibility over all org tokens.
			r.Route("/api-keys", func(r chi.Router) {
				r.Use(authMiddleware.RequirePermission("settings", "read"))
				r.Get("/", mcpTokenHandler.AdminListTokens)
				r.Group(func(r chi.Router) {
					r.Use(authMiddleware.RequirePermission("settings", "write"))
					r.Post("/", mcpTokenHandler.CreateToken)
					r.Delete("/{id}", mcpTokenHandler.AdminRevokeToken)
				})
			})
		})

		// Connectors — catalog, CRUD, sync, health, logs, metrics
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Use(rateLimiter.Limit)
			r.Route("/connectors", func(r chi.Router) {
				connectorHandler.RegisterRoutes(r, middleware.RequireManager)
			})
		})

		// OAuth callback — the provider redirects the browser here after
		// consent, carrying no session of ours, only the signed state token
		// minted by Authorize above; identity is recovered from that state,
		// not from auth middleware.
		r.Group(func(r chi.Router) {
			r.Use(rateLimiter.LimitAuth(120, time.Minute))
			r.Get("/connectors/oauth/{provider}/callback", connectorHandler.Callback)
		})

		// Webhooks — unauthenticated but signature-verified and IP-limited
		r.Group(func(r chi.Router) {
			r.Use(rateLimiter.LimitAuth(120, time.Minute))
			r.Post("/webhooks/{provider}", connectorHandler.HandleWebhook)
			// Zoom Cloud Recording (PE Phase F): registered unconditionally so
			// the URL is stable once the founder configures it in the Zoom
			// Marketplace app; inert (503) until ZOOM_* env vars are set.
			r.Post("/integrations/zoom/webhook", zoomWebhookHandler.Webhook)
			// WhatsApp Cloud API (PE Phase G): GET is Meta's one-time verify
			// handshake, POST is every inbound message after. Same
			// registered-but-inert contract as Zoom above.
			r.Get("/integrations/whatsapp/webhook", whatsappWebhookHandler.Verify)
			r.Post("/integrations/whatsapp/webhook", whatsappWebhookHandler.Webhook)
			// Nango auth webhooks (9B): Nango signs every delivery with the
			// environment secret key, so the endpoint is inert until the
			// signature verifies — and inert in the other sense too, if no
			// Nango connection has ever been recorded.
			r.Post("/integrations/nango/webhook", nangoWebhook.Webhook)
			// Stripe/Paystack (ADR-014): registered unconditionally, same
			// registered-but-inert contract as Zoom/WhatsApp above — inert
			// until STRIPE_*/PAYSTACK_* env vars are set, and each verifies
			// its own request signature rather than trusting the caller.
			r.Route("/billing/webhooks", func(r chi.Router) {
				billingHandler.RegisterWebhookRoutes(r)
			})
		})
	})

	// Fallback 404 handler
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"success":false,"error":{"code":"RESOURCE_NOT_FOUND","message":"Requested route is invalid"}}`))
	})

	// 16. Bind Server Listener
	srvAddr := fmt.Sprintf(":%s", cfg.App.Port)
	server := &http.Server{
		Addr:        srvAddr,
		Handler:     r,
		ReadTimeout: 15 * time.Second,
		// Must exceed the longest handler budget (answers: 90s).
		WriteTimeout: 100 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	shutdownChan := make(chan os.Signal, 1)
	signal.Notify(shutdownChan, os.Interrupt, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Info("HTTP Gateway listening for requests", slog.String("addr", srvAddr))
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("HTTP Server runtime crash", slog.Any("error", err))
			os.Exit(1)
		}
	}()

	// 17. Graceful Shutdown Block
	sig := <-shutdownChan
	log.Info("Shutdown signal intercepted", slog.String("signal", sig.String()))

	cancelWorker() // stop AI worker first
	connectorScheduler.Stop()
	syncWorkers.Stop() // hand running sync jobs back to the queue

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error("Server shutdown error", slog.Any("error", err))
	} else {
		log.Info("All active connections complete. Server stopped cleanly.")
	}
}

// cacheGDSForAllOrgs runs the nightly graph-algorithms cache warm for every
// organization, not just one hardcoded ID — the previous version only ever
// warmed org 00000000-0000-0000-0000-000000000001, leaving every other org's
// /graph/gds/metrics permanently cold. Sequential and low-frequency (daily),
// so no concurrency limiting is needed even as the org count grows.
func cacheGDSForAllOrgs(ctx context.Context, pool *pgxpool.Pool, twinSvc *appGraph.TwinService, log *slog.Logger) {
	rows, err := pool.Query(ctx, `SELECT id FROM organizations`)
	if err != nil {
		log.Error("GDS cache: failed to list organizations", slog.Any("error", err))
		return
	}
	defer rows.Close()

	var orgIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			log.Error("GDS cache: failed to scan organization id", slog.Any("error", err))
			continue
		}
		orgIDs = append(orgIDs, id)
	}

	for _, id := range orgIDs {
		orgUUID, err := uuid.Parse(id)
		if err != nil {
			log.Error("GDS cache: invalid organization id", slog.String("org_id", id), slog.Any("error", err))
			continue
		}
		if err := twinSvc.CacheGDSRun(ctx, orgUUID); err != nil {
			log.Warn("GDS cache: run failed for organization", slog.String("org_id", id), slog.Any("error", err))
		}
	}
}

// sampleIngestionBacklog refreshes the ingestion backlog gauge from the
// processing_jobs queue. Only the two pending states matter for the SLO
// (queued = waiting to be claimed, processing = claimed and running); the
// terminal states are reported too, when present, so a dashboard can show the
// whole queue at a glance. Bounded label set — the states are a fixed enum
// (chk_processing_jobs_status), never free text.
func sampleIngestionBacklog(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) {
	rows, err := pool.Query(ctx, `SELECT status, count(*) FROM processing_jobs GROUP BY status`)
	if err != nil {
		log.Warn("ingestion backlog sample failed", slog.Any("error", err))
		return
	}
	defer rows.Close()

	seen := map[string]struct{}{}
	for rows.Next() {
		var status string
		var n int64
		if err := rows.Scan(&status, &n); err != nil {
			log.Warn("ingestion backlog scan failed", slog.Any("error", err))
			return
		}
		metrics.SetIngestionBacklog(status, int(n))
		seen[status] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		log.Warn("ingestion backlog sample failed", slog.Any("error", err))
		return
	}
	// A state with no rows must read as zero, not as a stale value from before
	// the queue drained.
	for _, status := range []string{"queued", "processing", "completed", "failed", "cancelled"} {
		if _, ok := seen[status]; !ok {
			metrics.SetIngestionBacklog(status, 0)
		}
	}
}

// aiCredentialManager applies AI credentials saved in Settings to the live
// generation (qwen) and embedding (GLM) providers, and validates a candidate
// key with a real embedding call. emb is nil when the app booted with mock
// embeddings; Apply then updates only generation and a restart is needed to
// switch embeddings from mock to a real provider.
type aiCredentialManager struct {
	gen      *qwen.Provider
	emb      *postgresSearch.GLMEmbeddingProvider
	resolver *llmrouter.Resolver
}

func (m *aiCredentialManager) Apply(apiKey, baseURL, model string) {
	if m.gen != nil {
		m.gen.SetCredentials(apiKey, baseURL, model)
	}
	if m.emb != nil {
		m.emb.SetCredentials(apiKey, baseURL)
	}
	if m.resolver != nil {
		m.resolver.Invalidate()
	}
}

func (m *aiCredentialManager) InvalidateResolver() {
	if m.resolver != nil {
		m.resolver.Invalidate()
	}
}

func (m *aiCredentialManager) Test(ctx context.Context, apiKey, baseURL string) error {
	probe := postgresSearch.NewGLMEmbeddingProvider(apiKey, baseURL)
	_, err := probe.GenerateEmbedding(ctx, "connection test")
	return err
}

type docRepoSummaryAdapter struct {
	repo repositories.DocumentRepository
}

func (a *docRepoSummaryAdapter) ListDocumentSummaries(ctx context.Context, workspaceID uuid.UUID) ([]commitmentPkg.DocSummary, error) {
	if a.repo == nil {
		return nil, nil
	}
	docs, err := a.repo.ListByOrgPage(ctx, workspaceID.String(), 50, 0)
	if err != nil {
		return nil, err
	}
	out := make([]commitmentPkg.DocSummary, len(docs))
	for i, d := range docs {
		out[i] = commitmentPkg.DocSummary{ID: d.ID, Title: d.Title}
	}
	return out, nil
}

// skillsModelAdapter drafts skills with the workspace model (longer output
// than action drafts, low temperature: a procedure, not prose).
type skillsModelAdapter struct{ provider aiProviders.ModelProvider }

func (a *skillsModelAdapter) GenerateText(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	resp, err := a.provider.Generate(ctx, aiProviders.GenerateRequest{
		SystemPrompt: systemPrompt, UserPrompt: userPrompt, MaxTokens: 2500, Temperature: 0.2,
	})
	if err != nil {
		return "", err
	}
	return resp.Content, nil
}

// audioTranscriberAdapter lets the extractor package transcribe uploaded
// audio files with the configured provider.
type audioTranscriberAdapter struct{ t aiProviders.Transcriber }

func (a audioTranscriberAdapter) TranscribeFile(ctx context.Context, path string) (string, int, error) {
	out, err := a.t.Transcribe(ctx, aiProviders.TranscribeRequest{FilePath: path})
	if err != nil {
		return "", 0, err
	}
	return out.Text, out.DurationSeconds, nil
}

// skillsTranscriberAdapter transcribes Teach Breno narration.
type skillsTranscriberAdapter struct{ t aiProviders.Transcriber }

func (a *skillsTranscriberAdapter) TranscribeFile(ctx context.Context, path string) (string, error) {
	out, err := a.t.Transcribe(ctx, aiProviders.TranscribeRequest{FilePath: path})
	if err != nil {
		return "", err
	}
	return out.Text, nil
}

// skillsFrameAdapter describes screen-recording frames with the vision
// extractor.
type skillsFrameAdapter struct {
	vision *extractor.ImageVisionExtractor
}

func (a *skillsFrameAdapter) DescribeFrame(ctx context.Context, jpeg []byte) (string, error) {
	doc, err := a.vision.Extract(ctx, bytes.NewReader(jpeg))
	if err != nil {
		return "", err
	}
	return doc.RawText, nil
}

type actionsModelProviderAdapter struct {
	provider aiProviders.ModelProvider
}

func (a *actionsModelProviderAdapter) GenerateText(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	if a.provider == nil {
		return "", fmt.Errorf("no model provider")
	}
	resp, err := a.provider.Generate(ctx, aiProviders.GenerateRequest{
		SystemPrompt: systemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    800,
		Temperature:  0.3,
	})
	if err != nil {
		return "", err
	}
	return resp.Content, nil
}

// envOr reads an optional environment variable, falling back to a default
// rather than leaving a caller to repeat the same "" check everywhere.
func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// askDailyCap is how many answers the public "Ask Breno" endpoint may give per UTC day
// (ASK_BRENO_DAILY_CAP; 2000 when unset).
func askDailyCap() int {
	if n, err := strconv.Atoi(os.Getenv("ASK_BRENO_DAILY_CAP")); err == nil && n > 0 {
		return n
	}
	return 2000
}

// askModel is the model Ask Breno answers with. A chat wants a fast one, and the
// platform's general model (GEMINI_MODEL, or whatever routes first) is chosen for
// other work, so ASK_BRENO_MODEL names a Gemini model just for it, used with
// GEMINI_API_KEY. Unset, or without a key, it uses the platform model like everything else.
func askModel(platform aiProviders.ModelProvider) aiProviders.ModelProvider {
	model, key := os.Getenv("ASK_BRENO_MODEL"), os.Getenv("GEMINI_API_KEY")
	if model == "" || key == "" {
		return platform
	}
	return geminiProvider.New(geminiProvider.Config{APIKey: key, Model: model})
}
