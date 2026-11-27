package services

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	workerPollInterval = 3 * time.Second
	reaperInterval     = 30 * time.Second
	DefaultWorkerCount = 3
	maxWorkerCount     = 32
)

// AIWorkerService runs a small bounded pool of workers over processing_jobs.
//
// Each worker claims one job at a time with FOR UPDATE SKIP LOCKED (see
// ProcessingJobQueue.Claim), so workers in this process, workers on other
// replicas, and manual triggers partition the queue without a leader and
// without ever sharing a job: one long transcription occupies one worker,
// not the whole queue. A reaper reclaims jobs whose lease lapsed (a crashed
// or hung worker).
type AIWorkerService struct {
	pipeline *AIPipelineService
	log      *slog.Logger
	workers  int
	poll     time.Duration
	reap     time.Duration
	wake     chan struct{}
	instance string
}

func NewAIWorkerService(pipeline *AIPipelineService, log *slog.Logger) *AIWorkerService {
	host, _ := os.Hostname()
	if host == "" {
		host = "worker"
	}
	w := &AIWorkerService{
		pipeline: pipeline,
		log:      log,
		workers:  DefaultWorkerCount,
		poll:     workerPollInterval,
		reap:     reaperInterval,
		instance: fmt.Sprintf("%s-%s", host, uuid.NewString()[:8]),
	}
	w.wake = make(chan struct{}, maxWorkerCount)
	if pipeline != nil {
		pipeline.SetWakeHook(w.Wake)
	}
	return w
}

// SetConcurrency sets the pool size (clamped to 1..32). Call before Start.
func (w *AIWorkerService) SetConcurrency(n int) {
	if n < 1 {
		n = 1
	}
	if n > maxWorkerCount {
		n = maxWorkerCount
	}
	w.workers = n
}

// SetIntervals overrides the idle poll and reaper intervals (tests).
func (w *AIWorkerService) SetIntervals(poll, reap time.Duration) {
	if poll > 0 {
		w.poll = poll
	}
	if reap > 0 {
		w.reap = reap
	}
}

// Wake nudges idle workers to claim now (a retry was just queued).
func (w *AIWorkerService) Wake() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// Start launches the pool and the reaper; it returns immediately. The
// returned cancel stops claiming new work; in-flight jobs see their context
// cancelled and are re-queued for an immediate retry.
func (w *AIWorkerService) Start(ctx context.Context) context.CancelFunc {
	workerCtx, cancel := context.WithCancel(ctx) // #nosec G118 -- cancel is stored and called by Stop
	if w.pipeline == nil || w.pipeline.queue == nil {
		w.log.Error("ai worker not started: processing queue unavailable")
		return cancel
	}
	var wg sync.WaitGroup
	for i := 0; i < w.workers; i++ {
		wg.Add(1)
		id := fmt.Sprintf("%s-%d", w.instance, i)
		go func() {
			defer wg.Done()
			w.runWorker(workerCtx, id)
		}()
	}
	go w.runReaper(workerCtx)
	w.log.Info("ai worker pool started", "workers", w.workers, "poll_interval", w.poll, "lease", w.pipeline.lease)
	return func() {
		cancel()
		wg.Wait()
		w.log.Info("ai worker pool stopped gracefully")
	}
}

func (w *AIWorkerService) runWorker(ctx context.Context, workerID string) {
	for {
		if ctx.Err() != nil {
			return
		}
		jobs, err := w.pipeline.queue.Claim(ctx, workerID, 1, w.pipeline.lease)
		if err != nil && ctx.Err() == nil {
			w.log.Warn("worker: claim failed", "worker", workerID, "error", err)
		}
		if len(jobs) == 0 {
			select {
			case <-ctx.Done():
				return
			case <-w.wake:
			case <-time.After(w.poll):
			}
			continue
		}
		job := jobs[0]
		if err := w.pipeline.RunClaimed(ctx, job, workerID); err != nil {
			w.log.Error("worker: job failed", "worker", workerID, "job_id", job.ID, "doc_id", job.DocID, "attempt", job.Attempts, "error", err)
		}
	}
}

func (w *AIWorkerService) runReaper(ctx context.Context) {
	t := time.NewTicker(w.reap)
	defer t.Stop()
	for {
		// Reap at start too: jobs orphaned by the previous process's crash
		// come back without waiting a full interval.
		if n, err := w.pipeline.ReapExpired(ctx); err != nil && ctx.Err() == nil {
			w.log.Warn("reaper: failed", "error", err)
		} else if n > 0 {
			w.log.Warn("reaper: reclaimed jobs with lapsed leases", "count", n)
			w.Wake()
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
