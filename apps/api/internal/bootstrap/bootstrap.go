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
	"company-brain/api/internal/application/services"
	"company-brain/api/internal/config"
	"company-brain/api/internal/health"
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

	// 2. Initialize Structured Logger (Supports json or human-readable text)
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

	// 6. Initialize No-Op Security Scanner (reserves ClamAV hook)
	scanner := security.NewNoOpScanner()

	// 7. Initialize Application Services
	jobSvc := services.NewProcessingJobService(container.RepoRegistry.JobRepo)
	ingestionSvc := services.NewDocumentIngestionService(
		container.RepoRegistry.DocRepo,
		container.RepoRegistry.EvRepo,
		jobSvc,
		extractorRegistry,
		storageSvc,
		scanner,
		log,
	)

	// 8. Initialize HTTP Handlers
	documentHandler := dochttp.NewDocumentHandler(
		ingestionSvc,
		container.RepoRegistry.DocRepo,
		container.RepoRegistry.JobRepo,
		log,
	)

	// 9. Setup Routing Pipeline
	r := chi.NewRouter()

	// 10. Register Middleware in Explicit Order
	r.Use(middleware.RequestID)       // 1. Track tracing ID early
	r.Use(middleware.CORS)            // 2. Resolve browser controls
	r.Use(middleware.SecurityHeaders) // 3. Inject standard headers
	r.Use(middleware.RequestLogger)   // 4. Trace route execution metrics
	r.Use(middleware.Recovery)        // 5. Capture panics safely
	r.Use(middleware.Timeout(30 * time.Second)) // 6. Prevent hung connections
	r.Use(middleware.ContentJSON)     // 7. Force standard response header

	// 11. Register Router Modules (grouped under /api/v1)
	r.Route("/api/v1", func(r chi.Router) {
		// Health Module
		healthHandler := health.NewHealthHandler(
			cfg.Build.Version,
			cfg.Build.GitCommit,
			cfg.Build.BuildTime,
			cfg.App.Env,
			cfg.Build.Service,
			container.PG,
			container.Neo4j,
			container.Redis,
		)
		r.Method("GET", "/health", healthHandler)

		// Document Ingestion Module (grouped by route)
		r.Route("/documents", func(r chi.Router) {
			r.Post("/upload", documentHandler.Upload)
			r.Get("/", documentHandler.ListDocuments)
			r.Get("/{id}", documentHandler.GetDocument)
			r.Get("/{id}/status", documentHandler.GetDocumentStatus)
			r.Delete("/{id}", documentHandler.DeleteDocument)
		})
	})

	// Fallback 404 handler
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"success":false,"error":{"code":"RESOURCE_NOT_FOUND","message":"Requested route is invalid"}}`))
	})

	// 12. Bind Server Listener
	srvAddr := fmt.Sprintf(":%s", cfg.App.Port)
	server := &http.Server{
		Addr:         srvAddr,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Channel to capture termination signals
	shutdownChan := make(chan os.Signal, 1)
	signal.Notify(shutdownChan, os.Interrupt, syscall.SIGINT, syscall.SIGTERM)

	// Launch HTTP Server in background thread
	go func() {
		log.Info("HTTP Gateway listening for requests", slog.String("addr", srvAddr))
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("HTTP Server runtime crash", slog.Any("error", err))
			os.Exit(1)
		}
	}()

	// 13. Graceful Shutdown Block
	sig := <-shutdownChan
	log.Info("Shutdown signal intercepted. Initiating graceful termination sequence...", slog.String("signal", sig.String()))

	// Context with timeout to give in-flight requests 10 seconds to finish
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error("Server shutdown error: forcing connection terminate", slog.Any("error", err))
	} else {
		log.Info("All active connections complete. Server stopped cleanly.")
	}
}
