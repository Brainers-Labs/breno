package application

import (
	"context"
	"log/slog"
	"time"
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
	
	// Start Daily Decay worker (runs every 24 hours)
	go w.runDecayWorker()
}

func (w *WorkerPool) Stop() {
	w.log.Info("Stopping Intelligence Memory background workers...")
	w.cancel()
}

func (w *WorkerPool) runDecayWorker() {
	// For dev/hackathon convenience, we check decay every 1 hour,
	// but standard time-decay math accounts for true time diffs.
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-w.ctx.Done():
			return
		case <-ticker.C:
			w.log.Info("Running Memory Engine time-decay calculations...")
			ctx, cancel := context.WithTimeout(w.ctx, 10*time.Second)
			if err := w.engine.Decay(ctx); err != nil {
				w.log.Error("Time-decay calculation failed", slog.String("error", err.Error()))
			}
			cancel()
		}
	}
}
