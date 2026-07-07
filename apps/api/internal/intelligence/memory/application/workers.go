package application

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

type WorkerPool struct {
	engine *MemoryEngine
	log    *slog.Logger
	ctx    context.Context
	cancel context.CancelFunc
}

func NewWorkerPool(engine *MemoryEngine, log *slog.Logger) *WorkerPool {
	ctx, cancel := context.WithCancel(context.Background())
	return &WorkerPool{
		engine: engine,
		log:    log,
		ctx:    ctx,
		cancel: cancel,
	}
}

func (w *WorkerPool) Start() {
	w.log.Info("Starting Intelligence Memory background workers...")

	// Start Daily Decay worker (runs every 24 hours / 1 hour for dev convenience)
	go w.runDecayWorker()
	// Start Consolidation worker (runs every 1 hour)
	go w.runConsolidationWorker()
	// Start Pattern Discovery worker (runs every 1 hour)
	go w.runPatternWorker()
}

func (w *WorkerPool) Stop() {
	w.log.Info("Stopping Intelligence Memory background workers...")
	w.cancel()
}

func (w *WorkerPool) runDecayWorker() {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	orgID := uuid.MustParse("00000000-0000-0000-0000-000000000001") // Mock org for local loop
	for {
		select {
		case <-w.ctx.Done():
			return
		case <-ticker.C:
			w.log.Info("Running Memory Engine time-decay calculations...")
			ctx, cancel := context.WithTimeout(w.ctx, 10*time.Second)
			if err := w.engine.Decay(ctx); err != nil { // Call old decay
				w.log.Error("Time-decay calculation failed", slog.String("error", err.Error()))
			}
			if err := w.engine.ApplyAdaptiveDecay(ctx, orgID); err != nil { // Call adaptive decay
				w.log.Error("Adaptive time-decay calculation failed", slog.String("error", err.Error()))
			}
			cancel()
		}
	}
}

func (w *WorkerPool) runConsolidationWorker() {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	orgID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	for {
		select {
		case <-w.ctx.Done():
			return
		case <-ticker.C:
			w.log.Info("Running Memory Consolidation & Pruning worker...")
			ctx, cancel := context.WithTimeout(w.ctx, 10*time.Second)
			_, err := w.engine.Consolidate(ctx, orgID)
			if err != nil {
				w.log.Error("Consolidation run failed", slog.String("error", err.Error()))
			}
			cancel()
		}
	}
}

func (w *WorkerPool) runPatternWorker() {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	orgID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	for {
		select {
		case <-w.ctx.Done():
			return
		case <-ticker.C:
			w.log.Info("Running Pattern Discovery worker...")
			ctx, cancel := context.WithTimeout(w.ctx, 10*time.Second)
			_, err := w.engine.DiscoverPatterns(ctx, orgID)
			if err != nil {
				w.log.Error("Pattern discovery failed", slog.String("error", err.Error()))
			}
			cancel()
		}
	}
}
