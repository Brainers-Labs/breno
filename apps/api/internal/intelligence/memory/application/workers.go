package application

import (
	"context"
	"log/slog"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/intelligence/memory/domain"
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

// forEachOrg enumerates every org that has memory records and invokes fn once
// per org, so background maintenance covers all tenants, not just one.
func (w *WorkerPool) forEachOrg(ctx context.Context, fn func(ctx context.Context, orgID uuid.UUID)) error {
	orgIDs, err := w.engine.ListOrgIDs(ctx)
	if err != nil {
		return err
	}
	for _, orgID := range orgIDs {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Maintenance works on every memory in the org (private ones too), and
		// the connection is scoped to that org for row-level security.
		fn(domain.AsSystem(postgres.WithOrgID(ctx, orgID)), orgID)
	}
	return nil
}

func (w *WorkerPool) runDecayWorker() {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-w.ctx.Done():
			return
		case <-ticker.C:
			w.log.Info("Running Memory Engine time-decay calculations...")
			ctx, cancel := context.WithTimeout(w.ctx, 10*time.Second)
			w.runDecayPass(ctx)
			cancel()
		}
	}
}

func (w *WorkerPool) runDecayPass(ctx context.Context) {
	if err := w.engine.Decay(ctx); err != nil { // Call old decay
		w.log.Error("Time-decay calculation failed", slog.String("error", err.Error()))
	}
	err := w.forEachOrg(ctx, func(ctx context.Context, orgID uuid.UUID) {
		if err := w.engine.ApplyAdaptiveDecay(ctx, orgID); err != nil { // Call adaptive decay
			w.log.Error("Adaptive time-decay calculation failed",
				slog.String("org_id", orgID.String()), slog.String("error", err.Error()))
		}
	})
	if err != nil {
		w.log.Error("Failed to enumerate orgs for adaptive decay", slog.String("error", err.Error()))
	}
}

func (w *WorkerPool) runConsolidationWorker() {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-w.ctx.Done():
			return
		case <-ticker.C:
			w.log.Info("Running Memory Consolidation & Pruning worker...")
			ctx, cancel := context.WithTimeout(w.ctx, 10*time.Second)
			w.runConsolidationPass(ctx)
			cancel()
		}
	}
}

func (w *WorkerPool) runConsolidationPass(ctx context.Context) {
	err := w.forEachOrg(ctx, func(ctx context.Context, orgID uuid.UUID) {
		if _, err := w.engine.Consolidate(ctx, orgID); err != nil {
			w.log.Error("Consolidation run failed",
				slog.String("org_id", orgID.String()), slog.String("error", err.Error()))
		}
	})
	if err != nil {
		w.log.Error("Failed to enumerate orgs for consolidation", slog.String("error", err.Error()))
	}
}

func (w *WorkerPool) runPatternWorker() {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-w.ctx.Done():
			return
		case <-ticker.C:
			w.log.Info("Running Pattern Discovery worker...")
			ctx, cancel := context.WithTimeout(w.ctx, 10*time.Second)
			w.runPatternPass(ctx)
			cancel()
		}
	}
}

func (w *WorkerPool) runPatternPass(ctx context.Context) {
	err := w.forEachOrg(ctx, func(ctx context.Context, orgID uuid.UUID) {
		if _, err := w.engine.DiscoverPatterns(ctx, orgID); err != nil {
			w.log.Error("Pattern discovery failed",
				slog.String("org_id", orgID.String()), slog.String("error", err.Error()))
		}
	})
	if err != nil {
		w.log.Error("Failed to enumerate orgs for pattern discovery", slog.String("error", err.Error()))
	}
}
