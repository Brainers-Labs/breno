package repositories

import (
	"context"
	"company-brain/api/internal/domain/entities"
)

type ProcessingJobRepository interface {
	Create(ctx context.Context, job *entities.ProcessingJob) error
	GetByDocumentID(ctx context.Context, docID string) (*entities.ProcessingJob, error)
	GetByJobID(ctx context.Context, jobID string) (*entities.ProcessingJob, error)
	UpdateStatus(ctx context.Context, jobID, status, lastError string) error
	ListQueued(ctx context.Context, limit int) ([]*entities.ProcessingJob, error)
}
