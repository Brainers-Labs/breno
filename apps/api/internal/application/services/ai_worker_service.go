package services

import (
	"context"
	"log/slog"
	"time"
)

const (
	workerPollInterval = 5 * time.Second
	workerPollLimit    = 5 // max jobs to claim per poll cycle
)

// AIWorkerService is a background service that polls for queued processing jobs
// and dispatches them to the AIPipelineService.
//
// Design for MVP: single goroutine, one job at a time.
// Design for scale: replace with a distributed job queue (e.g. Asynq, Temporal).
type AIWorkerService struct {
	pipeline *AIPipelineService
	log      *slog.Logger
}

func NewAIWorkerService(pipeline *AIPipelineService, log *slog.Logger) *AIWorkerService {
	return &AIWorkerService{pipeline: pipeline, log: log}
}

// Start begins the polling loop in the background.
// It returns immediately; the loop runs in a goroutine.
// Call the returned cancel function to stop the worker gracefully.
func (w *AIWorkerService) Start(ctx context.Context) context.CancelFunc {
	workerCtx, cancel := context.WithCancel(ctx)
	go w.run(workerCtx)
	w.log.Info("ai worker started", "poll_interval", workerPollInterval, "batch_limit", workerPollLimit)
	return cancel
}

func (w *AIWorkerService) run(ctx context.Context) {
	ticker := time.NewTicker(workerPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			w.log.Info("ai worker stopped gracefully")
			return
		case <-ticker.C:
			w.processBatch(ctx)
		}
	}
}

func (w *AIWorkerService) processBatch(ctx context.Context) {
	jobs, err := w.pipeline.jobRepo.ListQueued(ctx, workerPollLimit)
	if err != nil {
		w.log.Warn("worker: failed to poll queued jobs", "error", err)
		return
	}
	if len(jobs) == 0 {
		return
	}

	w.log.Info("worker: processing batch", "job_count", len(jobs))
	for _, job := range jobs {
		if err := w.pipeline.ProcessJob(ctx, job.ID); err != nil {
			w.log.Error("worker: job failed",
				"job_id", job.ID,
				"doc_id", job.DocID,
				"error", err,
			)
		}
	}
}
