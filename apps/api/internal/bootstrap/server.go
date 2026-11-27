package bootstrap

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
)

func serve(r chi.Router, addr string, log *slog.Logger, stop func()) {
	// 16. Bind Server Listener
	srvAddr := addr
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

	stop()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error("Server shutdown error", slog.Any("error", err))
	} else {
		log.Info("All active connections complete. Server stopped cleanly.")
	}
}
