package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"company-brain/api/internal/ai/chunking"
	"company-brain/api/internal/ai/providers/glm"
	appGraph "company-brain/api/internal/application/graph"
	"company-brain/api/internal/application/services"
	"company-brain/api/internal/config"
	"company-brain/api/internal/health"
	infraGraph "company-brain/api/internal/infrastructure/graph"
	"company-brain/api/internal/infrastructure/extractor"
	"company-brain/api/internal/infrastructure/storage/local"
	dochttp "company-brain/api/internal/interfaces/http"
	"company-brain/api/internal/logger"
	"company-brain/api/internal/middleware"
	"company-brain/api/internal/security"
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

	// 3. Initialize Dependency Injection Container
	container, err := NewContainer(cfg)
	if err != nil {
		log.Error("Critical: failed to initialize dependencies", slog.Any("error", err))
		os.Exit(1)
	}
	defer container.Close()

	repos := container.RepoRegistry

	// 4. Initialize Extractor Registry — register format plugins
	extractorRegistry := extractor.NewRegistry()
	extractorRegistry.Register(extractor.NewTextExtractor())
	extractorRegistry.Register(extractor.NewDocxExtractor())
	extractorRegistry.Register(extractor.NewPdfExtractor())

	// 5. Initialize Local Storage Provider
	storagePath := cfg.App.StoragePath
	if storagePath == "" {
		storagePath = "./storage"
	}
	storageSvc := local.NewLocalStorage(storagePath)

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

	// 8. Initialize GLM AI Provider
	glmProvider := glm.New(glm.Config{
		APIKey:  cfg.AI.APIKey,
		BaseURL: cfg.AI.APIBase,
		Model:   cfg.AI.ModelName,
	})

	// 9. Initialize Document Chunker
	chunker := chunking.NewRecursiveChunker(chunking.DefaultConfig)

	// 9b. Initialize Graph Projection & Sync components
	graphRepo := infraGraph.NewNeo4jRepository(container.Neo4j, appGraph.NewSimpleCanonicalizer())
	syncSvc := appGraph.NewSyncService(graphRepo)
	projectionSvc := appGraph.NewProjectionService(syncSvc, repos.AIEntityRepo, repos.AIRelationRepo, log)

	// 10. Initialize AI Pipeline Service
	aiPipeline := services.NewAIPipelineService(
		repos.DocRepo,
		repos.EvRepo,
		repos.JobRepo,
		repos.AIEntityRepo,
		repos.AIRelationRepo,
		repos.AIAnalysisRepo,
		projectionSvc,
		glmProvider,
		chunker,
		log,
	)

	// 11. Initialize and Start Background AI Worker
	aiWorker := services.NewAIWorkerService(aiPipeline, log)
	workerCtx := context.Background()
	cancelWorker := aiWorker.Start(workerCtx)
	defer cancelWorker()

	// 11b. Initialize Graph Explorer services
	explorerSvc := appGraph.NewExplorerService(graphRepo)
	searchSvc := appGraph.NewSearchService(graphRepo)
	statsSvc := appGraph.NewStatisticsService(graphRepo)

	// 12. Initialize HTTP Handlers
	documentHandler := dochttp.NewDocumentHandler(
		ingestionSvc,
		repos.DocRepo,
		repos.JobRepo,
		log,
	)
	processingHandler := dochttp.NewProcessingHandler(
		aiPipeline,
		repos.JobRepo,
		repos.AIEntityRepo,
		repos.AIRelationRepo,
		repos.AIAnalysisRepo,
		log,
	)
	graphHandler := dochttp.NewGraphHandler(
		explorerSvc,
		searchSvc,
		statsSvc,
		log,
	)

	// 13. Setup Routing Pipeline
	r := chi.NewRouter()

	// 14. Register Middleware in Explicit Order
	r.Use(middleware.RequestID)
	r.Use(middleware.CORS)
	r.Use(middleware.SecurityHeaders)
	r.Use(middleware.RequestLogger)
	r.Use(middleware.Recovery)
	r.Use(middleware.Timeout(30 * time.Second))
	r.Use(middleware.ContentJSON)

	// 15. Register Router Modules (grouped under /api/v1)
	r.Route("/api/v1", func(r chi.Router) {
		// Health
		healthHandler := health.NewHealthHandler(
			cfg.Build.Version, cfg.Build.GitCommit,
			cfg.Build.BuildTime, cfg.App.Env,
			cfg.Build.Service,
			container.PG, container.Neo4j, container.Redis,
		)
		r.Method("GET", "/health", healthHandler)

		// Documents — ingestion + CRUD
		r.Route("/documents", func(r chi.Router) {
			r.Post("/upload", documentHandler.Upload)
			r.Get("/", documentHandler.ListDocuments)
			r.Get("/{id}", documentHandler.GetDocument)
			r.Get("/{id}/status", documentHandler.GetDocumentStatus)
			r.Get("/{id}/analysis", processingHandler.GetDocumentAnalysis)
			r.Delete("/{id}", documentHandler.DeleteDocument)
		})

		// Processing — AI pipeline control
		r.Route("/processing", func(r chi.Router) {
			r.Post("/run/{documentId}", processingHandler.TriggerProcessing)
			r.Get("/status/{jobId}", processingHandler.GetProcessingStatus)
		})

		// Graph — Knowledge Graph Exploration APIs
		r.Route("/graph", func(r chi.Router) {
			r.Get("/", graphHandler.GetGraph)
			r.Get("/nodes", graphHandler.GetNodes)
			r.Get("/edges", graphHandler.GetEdges)
			r.Get("/node/{id}", graphHandler.GetNodeByID)
			r.Get("/node/{id}/relationships", graphHandler.GetNodeRelationships)
			r.Get("/node/{id}/evidence", graphHandler.GetNodeEvidence)
			r.Post("/search", graphHandler.Search)
			r.Get("/statistics", graphHandler.GetStatistics)
			r.Get("/subgraph", graphHandler.GetSubgraph)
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
		Addr:         srvAddr,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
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

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error("Server shutdown error", slog.Any("error", err))
	} else {
		log.Info("All active connections complete. Server stopped cleanly.")
	}
}
