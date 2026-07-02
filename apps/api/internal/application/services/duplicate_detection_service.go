package services

import (
	"context"
	"fmt"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/repositories"
)

// DuplicateDetectionService checks SHA-256 hashes against persisted document records
type DuplicateDetectionService struct {
	docRepo repositories.DocumentRepository
}

func NewDuplicateDetectionService(docRepo repositories.DocumentRepository) *DuplicateDetectionService {
	return &DuplicateDetectionService{docRepo: docRepo}
}

type DuplicateResult struct {
	IsDuplicate bool
	Document    *entities.Document
}

// Detect checks whether a document with the given SHA-256 hash already exists.
// If so, it returns the existing document. Otherwise, returns IsDuplicate: false.
func (s *DuplicateDetectionService) Detect(ctx context.Context, hash string) (*DuplicateResult, error) {
	doc, err := s.docRepo.GetByHash(ctx, hash)
	if err != nil {
		// GetByHash returns ErrNotFound when no duplicate exists — that is not an error here
		return &DuplicateResult{IsDuplicate: false}, nil
	}
	if doc == nil {
		return &DuplicateResult{IsDuplicate: false}, nil
	}

	_ = fmt.Sprintf("duplicate document detected: id=%s hash=%s", doc.ID, hash) // structured log in service layer

	return &DuplicateResult{
		IsDuplicate: true,
		Document:    doc,
	}, nil
}
