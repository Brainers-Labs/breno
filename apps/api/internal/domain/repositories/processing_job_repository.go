package repositories

import (
	"company-brain/api/internal/domain/entities"
	"context"
	"time"
)

type ProcessingJobRepository interface {
	Create(ctx context.Context, job *entities.ProcessingJob) error
	GetByDocumentID(ctx context.Context, docID string) (*entities.ProcessingJob, error)
	GetByJobID(ctx context.Context, jobID string) (*entities.ProcessingJob, error)
	UpdateStatus(ctx context.Context, jobID, status, lastError string) error
	ListQueued(ctx context.Context, limit int) ([]*entities.ProcessingJob, error)
}

// ProcessingJobQueue is the leasing side of processing_jobs (migration 089),
// kept apart from ProcessingJobRepository so existing fakes stay valid.
//
// Every mutation that ends a run is fenced on (status='processing',
// worker_id): a worker whose lease lapsed and whose job was reclaimed cannot
// overwrite the new owner's outcome.
type ProcessingJobQueue interface {
	// Claim atomically takes up to limit due, queued jobs (FOR UPDATE SKIP
	// LOCKED), marking them processing under workerID with a lease. Two
	// concurrent claimers never receive the same job, and a document with a
	// job already in flight is skipped.
	Claim(ctx context.Context, workerID string, limit int, lease time.Duration) ([]*entities.ProcessingJob, error)
	// ClaimByID claims one specific queued, due job; ErrNotFound when it is
	// not claimable (missing, not queued, backing off, or another job of its
	// document runs).
	ClaimByID(ctx context.Context, jobID, workerID string, lease time.Duration) (*entities.ProcessingJob, error)
	// RenewLease extends a held lease; ErrNotFound when the lease was lost.
	RenewLease(ctx context.Context, jobID, workerID string, lease time.Duration) error
	// Complete marks a held job completed, recording any enrichment warning.
	Complete(ctx context.Context, jobID, workerID, enrichmentWarning string) error
	// Fail ends a held run. retryAt != nil re-queues it for that time
	// (transient failure); nil marks it failed for good.
	Fail(ctx context.Context, jobID, workerID, reason string, retryAt *time.Time) error
	// ClearForceCapture drops the re-fetch flag once a capture succeeded.
	ClearForceCapture(ctx context.Context, jobID string) error
	// Requeue resets a job for a fresh run now (manual retry): attempts 0,
	// error and warning cleared. Returns false (no change) while the job is
	// processing — a run in flight is never yanked from its worker.
	Requeue(ctx context.Context, jobID string, forceCapture bool) (bool, error)
	// ReapExpired reclaims processing jobs whose lease lapsed: back to queued,
	// or failed once attempts are exhausted. Returns the jobs it touched.
	ReapExpired(ctx context.Context, limit int) ([]*entities.ProcessingJob, error)
	// LatestForDocs returns each document's most recent job.
	LatestForDocs(ctx context.Context, docIDs []string) (map[string]*entities.ProcessingJob, error)
}
