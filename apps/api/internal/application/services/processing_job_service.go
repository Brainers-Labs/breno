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

// Create inserts a new QUEUED processing job record linked to the given
// document. orgID stamps the owning tenant so the background worker can engage
// Row-Level Security before touching evidence/documents (see migration 029).
func (s *ProcessingJobService) Create(ctx context.Context, documentID, orgID string) (*entities.ProcessingJob, error) {
	return s.CreateSized(ctx, documentID, orgID, 0)
}

// HeavyDocumentBytes is the size from which a document is a "heavy" job: about
// 1 MiB of text is hundreds of sections and takes a worker minutes.
const HeavyDocumentBytes = 1 << 20

// CreateSized creates the job for a document of sizeBytes. A big document is
// marked heavy, so the queue runs only one at a time and small ones are not kept
// waiting behind it.
func (s *ProcessingJobService) CreateSized(ctx context.Context, documentID, orgID string, sizeBytes int64) (*entities.ProcessingJob, error) {
	now := time.Now()
	job := &entities.ProcessingJob{
		ID:        uuid.New().String(),
		DocID:     documentID,
		OrgID:     orgID,
		Status:    "queued",
		WorkerID:  "",
		CreatedAt: now,
		UpdatedAt: now,
		Heavy:     sizeBytes >= HeavyDocumentBytes,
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
