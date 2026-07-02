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

	"company-brain/api/internal/config"
	"company-brain/api/internal/health"
	"company-brain/api/internal/logger"
	"company-brain/api/internal/middleware"
	"github.com/go-chi/chi/v5"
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

	// 4. Initialize central Service Registry
	_ = NewServiceRegistry(cfg, container)

	// 5. Setup Routing Pipeline
	r := chi.NewRouter()

	// 6. Register Middleware in Explicit Order
	r.Use(middleware.RequestID)       // 1. Track tracing ID early
	r.Use(middleware.CORS)            // 2. Resolve browser controls
	r.Use(middleware.SecurityHeaders) // 3. Inject standard headers
	r.Use(middleware.RequestLogger)   // 4. Trace route execution metrics
	r.Use(middleware.Recovery)        // 5. Capture panics safely
	r.Use(middleware.Timeout(30 * time.Second)) // 6. Prevent hung connections
	r.Use(middleware.ContentJSON)     // 7. Force standard response header

	// 7. Register Router Modules
	r.Route("/api/v1", func(r chi.Router) {
		// Health Module
		healthHandler := health.NewHealthHandler(
			cfg.Build.Version,
			cfg.Build.GitCommit,
			cfg.Build.BuildTime,
			cfg.App.Env,
			cfg.Build.Service,
			container.DB,
			container.Config.Redis.Host,
			container.Config.Redis.Port,
			container.Config.Neo4j.URI,
		)
		r.Method("GET", "/health", healthHandler)
	})

	// Fallback 404 handler
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"success":false,"error":{"code":"RESOURCE_NOT_FOUND","message":"Requested route is invalid"}}`))
	})

	// 8. Bind Server Listener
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

	// 9. Graceful Shutdown Block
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
