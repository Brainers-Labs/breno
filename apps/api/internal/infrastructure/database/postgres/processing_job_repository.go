package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/repositories"
	appErrors "company-brain/api/internal/shared/errors"
	"github.com/jackc/pgx/v5"
)

// jobColumns is the one SELECT/RETURNING list every job read scans with
// scanJob. worker_id and error_message are nullable in the schema.
const jobColumns = `
	id, doc_id, COALESCE(org_id::text, ''), status, COALESCE(worker_id, ''), COALESCE(error_message, ''),
	started_at, completed_at, created_at, updated_at,
	attempts, max_attempts, next_attempt_at, lease_expires_at, force_capture, COALESCE(enrichment_warning, '')`

// jobColumnsJ is jobColumns qualified with the alias "j", for UPDATE …
// RETURNING where an unqualified name would be ambiguous with a CTE column.
const jobColumnsJ = `
	j.id, j.doc_id, COALESCE(j.org_id::text, ''), j.status, COALESCE(j.worker_id, ''), COALESCE(j.error_message, ''),
	j.started_at, j.completed_at, j.created_at, j.updated_at,
	j.attempts, j.max_attempts, j.next_attempt_at, j.lease_expires_at, j.force_capture, COALESCE(j.enrichment_warning, '')`

const (
	jobInsert = `
		INSERT INTO processing_jobs (id, doc_id, org_id, status, worker_id, error_message, created_at, updated_at, heavy)
		VALUES ($1, $2, NULLIF($3,'')::uuid, $4, $5, $6, $7, $8, $9);
	`
	jobGetByDocID = `
		SELECT ` + jobColumns + `
		FROM processing_jobs
		WHERE doc_id = $1
		ORDER BY created_at DESC
		LIMIT 1;
	`
	jobGetByID = `
		SELECT ` + jobColumns + `
		FROM processing_jobs
		WHERE id = $1;
	`
	jobUpdateStatus = `
		UPDATE processing_jobs
		SET status = $1, error_message = $2, updated_at = $3
		WHERE id = $4;
	`
	jobListQueued = `
		SELECT ` + jobColumns + `
		FROM processing_jobs
		WHERE status = 'queued'
		ORDER BY created_at ASC
		LIMIT $1;
	`

	// jobClaim takes due queued jobs with SKIP LOCKED, so concurrent claimers
	// (pool workers, replicas, a manual trigger) partition the queue instead
	// of sharing rows. A document with a job already in flight is skipped
	// (an edit re-queue must not race the run it supersedes), and DISTINCT ON
	// keeps one claim from taking two jobs of the same document.
	//
	// At most one heavy job (a big document) runs at a time: a heavy job is not a
	// candidate while another is processing, and one claim takes at most one, so
	// the other workers keep serving the small ones.
	jobClaim = `
		WITH candidates AS (
			SELECT pj.id, pj.doc_id, pj.next_attempt_at, pj.created_at, pj.heavy
			FROM processing_jobs pj
			WHERE pj.status = 'queued'
			  AND pj.next_attempt_at <= now()
			  AND NOT EXISTS (
				SELECT 1 FROM processing_jobs o
				WHERE o.doc_id = pj.doc_id AND o.status = 'processing'
			  )
			  AND NOT (pj.heavy AND EXISTS (
				SELECT 1 FROM processing_jobs h
				WHERE h.heavy AND h.status = 'processing'
			  ))
			ORDER BY pj.next_attempt_at, pj.created_at
			LIMIT $1 * 4
			FOR UPDATE OF pj SKIP LOCKED
		), ranked AS (
			SELECT id, next_attempt_at, created_at,
			       CASE WHEN heavy THEN ROW_NUMBER() OVER (PARTITION BY heavy ORDER BY next_attempt_at, created_at) ELSE 0 END AS heavy_rank
			FROM (
				SELECT DISTINCT ON (doc_id) id, heavy, next_attempt_at, created_at
				FROM candidates
				ORDER BY doc_id, next_attempt_at, created_at
			) one_per_doc
		), picked AS (
			SELECT id FROM ranked
			WHERE heavy_rank <= 1
			ORDER BY next_attempt_at, created_at
			LIMIT $1
		)
		UPDATE processing_jobs j
		SET status = 'processing', worker_id = $2, attempts = j.attempts + 1,
		    started_at = now(), completed_at = NULL,
		    lease_expires_at = now() + make_interval(secs => $3), updated_at = now()
		FROM picked
		WHERE j.id = picked.id
		RETURNING ` + jobColumnsJ + `;
	`
	jobClaimByID = `
		UPDATE processing_jobs j
		SET status = 'processing', worker_id = $2, attempts = j.attempts + 1,
		    started_at = now(), completed_at = NULL,
		    lease_expires_at = now() + make_interval(secs => $3), updated_at = now()
		WHERE j.id = (
			SELECT pj.id FROM processing_jobs pj
			WHERE pj.id = $1 AND pj.status = 'queued' AND pj.next_attempt_at <= now()
			  AND NOT EXISTS (
				SELECT 1 FROM processing_jobs o
				WHERE o.doc_id = pj.doc_id AND o.status = 'processing'
			  )
			FOR UPDATE SKIP LOCKED
		)
		RETURNING ` + jobColumnsJ + `;
	`
	jobRenewLease = `
		UPDATE processing_jobs
		SET lease_expires_at = now() + make_interval(secs => $3), updated_at = now()
		WHERE id = $1 AND worker_id = $2 AND status = 'processing';
	`
	jobComplete = `
		UPDATE processing_jobs
		SET status = 'completed', error_message = '', enrichment_warning = NULLIF($3, ''),
		    completed_at = now(), lease_expires_at = NULL, force_capture = FALSE, updated_at = now()
		WHERE id = $1 AND worker_id = $2 AND status = 'processing';
	`
	// jobFail: $4 NULL => permanent; otherwise re-queue for $4.
	jobFail = `
		UPDATE processing_jobs
		SET status = CASE WHEN $4::timestamptz IS NULL THEN 'failed' ELSE 'queued' END,
		    error_message = $3,
		    next_attempt_at = COALESCE($4::timestamptz, next_attempt_at),
		    completed_at = CASE WHEN $4::timestamptz IS NULL THEN now() ELSE NULL END,
		    lease_expires_at = NULL, worker_id = '', updated_at = now()
		WHERE id = $1 AND worker_id = $2 AND status = 'processing';
	`
	jobClearForceCapture = `
		UPDATE processing_jobs SET force_capture = FALSE, updated_at = now() WHERE id = $1;
	`
	jobRequeue = `
		UPDATE processing_jobs
		SET status = 'queued', attempts = 0, next_attempt_at = now(), error_message = '',
		    enrichment_warning = NULL, lease_expires_at = NULL, worker_id = '',
		    started_at = NULL, completed_at = NULL, force_capture = $2, updated_at = now()
		WHERE id = $1 AND status <> 'processing';
	`
	// jobReap: a lapsed lease means the worker died or hung. Back to the
	// queue while attempts remain (the claim already counted the lost run),
	// failed with a reason once they are exhausted.
	jobReap = `
		WITH expired AS (
			SELECT id FROM processing_jobs
			WHERE status = 'processing' AND lease_expires_at IS NOT NULL AND lease_expires_at < now()
			ORDER BY lease_expires_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE processing_jobs j
		SET status = CASE WHEN j.attempts >= j.max_attempts THEN 'failed' ELSE 'queued' END,
		    error_message = CASE WHEN j.attempts >= j.max_attempts
		        THEN 'Processing timed out ' || j.attempts || ' time(s); giving up.'
		        ELSE COALESCE(NULLIF(j.error_message, ''), 'Processing was interrupted; retrying.') END,
		    next_attempt_at = now(), lease_expires_at = NULL, worker_id = '',
		    completed_at = CASE WHEN j.attempts >= j.max_attempts THEN now() ELSE NULL END,
		    updated_at = now()
		FROM expired
		WHERE j.id = expired.id
		RETURNING ` + jobColumnsJ + `;
	`
	jobLatestForDocs = `
		SELECT DISTINCT ON (doc_id) ` + jobColumns + `
		FROM processing_jobs
		WHERE doc_id = ANY($1::uuid[])
		ORDER BY doc_id, created_at DESC;
	`
)

type ProcessingJobRepositoryImpl struct {
	client *Client
}

// The pipeline and worker find the queue by type assertion; fail the build,
// not the queue, if a method drifts.
var _ repositories.ProcessingJobQueue = (*ProcessingJobRepositoryImpl)(nil)

func NewProcessingJobRepository(client *Client) repositories.ProcessingJobRepository {
	return &ProcessingJobRepositoryImpl{client: client}
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanJob(row rowScanner) (*entities.ProcessingJob, error) {
	var job entities.ProcessingJob
	if err := row.Scan(
		&job.ID, &job.DocID, &job.OrgID, &job.Status, &job.WorkerID, &job.ErrorMessage,
		&job.StartedAt, &job.CompletedAt, &job.CreatedAt, &job.UpdatedAt,
		&job.Attempts, &job.MaxAttempts, &job.NextAttemptAt, &job.LeaseExpiresAt, &job.ForceCapture, &job.EnrichmentWarning,
	); err != nil {
		return nil, err
	}
	return &job, nil
}

func (r *ProcessingJobRepositoryImpl) queryJobs(ctx context.Context, q string, args ...any) ([]*entities.ProcessingJob, error) {
	rows, err := r.client.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobs []*entities.ProcessingJob
	for rows.Next() {
		job, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

func (r *ProcessingJobRepositoryImpl) Create(ctx context.Context, job *entities.ProcessingJob) error {
	_, err := r.client.Pool.Exec(ctx, jobInsert,
		job.ID, job.DocID, job.OrgID, job.Status, job.WorkerID, job.ErrorMessage, job.CreatedAt, job.UpdatedAt, job.Heavy,
	)
	if err != nil {
		return fmt.Errorf("failed to create processing job: %w", err)
	}
	return nil
}

func (r *ProcessingJobRepositoryImpl) GetByDocumentID(ctx context.Context, docID string) (*entities.ProcessingJob, error) {
	job, err := scanJob(r.client.Pool.QueryRow(ctx, jobGetByDocID, docID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, appErrors.ErrNotFound
		}
		return nil, fmt.Errorf("query processing job by doc failed: %w", err)
	}
	return job, nil
}

func (r *ProcessingJobRepositoryImpl) GetByJobID(ctx context.Context, jobID string) (*entities.ProcessingJob, error) {
	job, err := scanJob(r.client.Pool.QueryRow(ctx, jobGetByID, jobID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, appErrors.ErrNotFound
		}
		return nil, fmt.Errorf("query processing job by id failed: %w", err)
	}
	return job, nil
}

func (r *ProcessingJobRepositoryImpl) UpdateStatus(ctx context.Context, jobID, status, lastError string) error {
	_, err := r.client.Pool.Exec(ctx, jobUpdateStatus, status, lastError, time.Now(), jobID)
	if err != nil {
		return fmt.Errorf("failed to update processing job status: %w", err)
	}
	return nil
}

// ListQueued is a read-only peek (no claim). Processing goes through Claim.
func (r *ProcessingJobRepositoryImpl) ListQueued(ctx context.Context, limit int) ([]*entities.ProcessingJob, error) {
	jobs, err := r.queryJobs(ctx, jobListQueued, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to list queued jobs: %w", err)
	}
	return jobs, nil
}

func (r *ProcessingJobRepositoryImpl) Claim(ctx context.Context, workerID string, limit int, lease time.Duration) ([]*entities.ProcessingJob, error) {
	if limit <= 0 {
		return nil, nil
	}
	jobs, err := r.queryJobs(ctx, jobClaim, limit, workerID, lease.Seconds())
	if err != nil {
		return nil, fmt.Errorf("failed to claim processing jobs: %w", err)
	}
	return jobs, nil
}

func (r *ProcessingJobRepositoryImpl) ClaimByID(ctx context.Context, jobID, workerID string, lease time.Duration) (*entities.ProcessingJob, error) {
	job, err := scanJob(r.client.Pool.QueryRow(ctx, jobClaimByID, jobID, workerID, lease.Seconds()))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, appErrors.ErrNotFound
		}
		return nil, fmt.Errorf("failed to claim processing job: %w", err)
	}
	return job, nil
}

func (r *ProcessingJobRepositoryImpl) RenewLease(ctx context.Context, jobID, workerID string, lease time.Duration) error {
	tag, err := r.client.Pool.Exec(ctx, jobRenewLease, jobID, workerID, lease.Seconds())
	if err != nil {
		return fmt.Errorf("failed to renew job lease: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return appErrors.ErrNotFound
	}
	return nil
}

func (r *ProcessingJobRepositoryImpl) Complete(ctx context.Context, jobID, workerID, enrichmentWarning string) error {
	tag, err := r.client.Pool.Exec(ctx, jobComplete, jobID, workerID, enrichmentWarning)
	if err != nil {
		return fmt.Errorf("failed to complete job: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return appErrors.ErrNotFound
	}
	return nil
}

func (r *ProcessingJobRepositoryImpl) Fail(ctx context.Context, jobID, workerID, reason string, retryAt *time.Time) error {
	tag, err := r.client.Pool.Exec(ctx, jobFail, jobID, workerID, reason, retryAt)
	if err != nil {
		return fmt.Errorf("failed to record job failure: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return appErrors.ErrNotFound
	}
	return nil
}

func (r *ProcessingJobRepositoryImpl) ClearForceCapture(ctx context.Context, jobID string) error {
	if _, err := r.client.Pool.Exec(ctx, jobClearForceCapture, jobID); err != nil {
		return fmt.Errorf("failed to clear force_capture: %w", err)
	}
	return nil
}

func (r *ProcessingJobRepositoryImpl) Requeue(ctx context.Context, jobID string, forceCapture bool) (bool, error) {
	tag, err := r.client.Pool.Exec(ctx, jobRequeue, jobID, forceCapture)
	if err != nil {
		return false, fmt.Errorf("failed to requeue job: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *ProcessingJobRepositoryImpl) ReapExpired(ctx context.Context, limit int) ([]*entities.ProcessingJob, error) {
	jobs, err := r.queryJobs(ctx, jobReap, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to reap expired jobs: %w", err)
	}
	return jobs, nil
}

func (r *ProcessingJobRepositoryImpl) LatestForDocs(ctx context.Context, docIDs []string) (map[string]*entities.ProcessingJob, error) {
	out := make(map[string]*entities.ProcessingJob, len(docIDs))
	if len(docIDs) == 0 {
		return out, nil
	}
	jobs, err := r.queryJobs(ctx, jobLatestForDocs, docIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to load latest jobs: %w", err)
	}
	for _, j := range jobs {
		out[j.DocID] = j
	}
	return out, nil
}
