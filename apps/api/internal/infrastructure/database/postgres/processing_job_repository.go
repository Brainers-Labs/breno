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

const (
	jobInsert = `
		INSERT INTO processing_jobs (id, doc_id, org_id, status, worker_id, error_message, created_at, updated_at)
		VALUES ($1, $2, NULLIF($3,'')::uuid, $4, $5, $6, $7, $8);
	`
	jobGetByDocID = `
		SELECT id, doc_id, COALESCE(org_id::text, ''), status, worker_id, error_message, started_at, completed_at, created_at, updated_at
		FROM processing_jobs
		WHERE doc_id = $1
		ORDER BY created_at DESC
		LIMIT 1;
	`
	jobGetByID = `
		SELECT id, doc_id, COALESCE(org_id::text, ''), status, worker_id, error_message, started_at, completed_at, created_at, updated_at
		FROM processing_jobs
		WHERE id = $1;
	`
	jobUpdateStatus = `
		UPDATE processing_jobs
		SET status = $1, error_message = $2, updated_at = $3
		WHERE id = $4;
	`
	jobListQueued = `
		SELECT id, doc_id, COALESCE(org_id::text, ''), status, worker_id, error_message, started_at, completed_at, created_at, updated_at
		FROM processing_jobs
		WHERE status = 'queued'
		ORDER BY created_at ASC
		LIMIT $1;
	`
)

type ProcessingJobRepositoryImpl struct {
	client *Client
}

func NewProcessingJobRepository(client *Client) repositories.ProcessingJobRepository {
	return &ProcessingJobRepositoryImpl{client: client}
}

func (r *ProcessingJobRepositoryImpl) Create(ctx context.Context, job *entities.ProcessingJob) error {
	_, err := r.client.Pool.Exec(ctx, jobInsert,
		job.ID, job.DocID, job.OrgID, job.Status, job.WorkerID, job.ErrorMessage, job.CreatedAt, job.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create processing job: %w", err)
	}
	return nil
}

func (r *ProcessingJobRepositoryImpl) GetByDocumentID(ctx context.Context, docID string) (*entities.ProcessingJob, error) {
	var job entities.ProcessingJob
	err := r.client.Pool.QueryRow(ctx, jobGetByDocID, docID).Scan(
		&job.ID, &job.DocID, &job.OrgID, &job.Status, &job.WorkerID, &job.ErrorMessage,
		&job.StartedAt, &job.CompletedAt, &job.CreatedAt, &job.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, appErrors.ErrNotFound
		}
		return nil, fmt.Errorf("query processing job by doc failed: %w", err)
	}
	return &job, nil
}

func (r *ProcessingJobRepositoryImpl) GetByJobID(ctx context.Context, jobID string) (*entities.ProcessingJob, error) {
	var job entities.ProcessingJob
	err := r.client.Pool.QueryRow(ctx, jobGetByID, jobID).Scan(
		&job.ID, &job.DocID, &job.OrgID, &job.Status, &job.WorkerID, &job.ErrorMessage,
		&job.StartedAt, &job.CompletedAt, &job.CreatedAt, &job.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, appErrors.ErrNotFound
		}
		return nil, fmt.Errorf("query processing job by id failed: %w", err)
	}
	return &job, nil
}

func (r *ProcessingJobRepositoryImpl) UpdateStatus(ctx context.Context, jobID, status, lastError string) error {
	_, err := r.client.Pool.Exec(ctx, jobUpdateStatus, status, lastError, time.Now(), jobID)
	if err != nil {
		return fmt.Errorf("failed to update processing job status: %w", err)
	}
	return nil
}

func (r *ProcessingJobRepositoryImpl) ListQueued(ctx context.Context, limit int) ([]*entities.ProcessingJob, error) {
	rows, err := r.client.Pool.Query(ctx, jobListQueued, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to list queued jobs: %w", err)
	}
	defer rows.Close()

	var jobs []*entities.ProcessingJob
	for rows.Next() {
		var job entities.ProcessingJob
		if err := rows.Scan(
			&job.ID, &job.DocID, &job.OrgID, &job.Status, &job.WorkerID, &job.ErrorMessage,
			&job.StartedAt, &job.CompletedAt, &job.CreatedAt, &job.UpdatedAt,
		); err != nil {
			return nil, err
		}
		jobs = append(jobs, &job)
	}
	return jobs, nil
}
