package services

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/repositories"
	"github.com/google/uuid"
)

// ProcessingJobService creates and retrieves processing job records.
//
// BOUNDARY NOTE: This service ONLY creates job records — it does NOT execute them.
// AI extraction, knowledge graph construction, and semantic analysis begin in Phase 2.7+.
// This is the hard boundary between ingestion and AI processing.
type ProcessingJobService struct {
	jobRepo repositories.ProcessingJobRepository
}

func NewProcessingJobService(jobRepo repositories.ProcessingJobRepository) *ProcessingJobService {
	return &ProcessingJobService{jobRepo: jobRepo}
}

// Create inserts a new QUEUED processing job record linked to the given document
func (s *ProcessingJobService) Create(ctx context.Context, documentID string) (*entities.ProcessingJob, error) {
	now := time.Now()
	job := &entities.ProcessingJob{
		ID:        uuid.New().String(),
		DocID:     documentID,
		Status:    "queued",
		WorkerID:  "",
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := s.jobRepo.Create(ctx, job); err != nil {
		return nil, fmt.Errorf("failed to create processing job: %w", err)
	}

	return job, nil
}

// GetByDocument retrieves the active processing job for a given document ID
func (s *ProcessingJobService) GetByDocument(ctx context.Context, documentID string) (*entities.ProcessingJob, error) {
	job, err := s.jobRepo.GetByDocumentID(ctx, documentID)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve processing job: %w", err)
	}
	return job, nil
}
