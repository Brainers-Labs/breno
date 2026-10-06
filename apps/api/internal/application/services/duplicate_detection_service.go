package services

import (
	"context"
	"errors"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/repositories"
	appErrors "company-brain/api/internal/shared/errors"
)

// DuplicateDetectionService checks SHA-256 hashes against one org's persisted
// document records. A nil lookup disables dedupe (every upload is new).
type DuplicateDetectionService struct {
	lookup repositories.DocumentHashLookup
}

func NewDuplicateDetectionService(lookup repositories.DocumentHashLookup) *DuplicateDetectionService {
	return &DuplicateDetectionService{lookup: lookup}
}

type DuplicateResult struct {
	IsDuplicate bool
	Document    *entities.Document
}

// Detect reports whether orgID already holds a live document with this hash.
// Documents in other workspaces are never considered: the same bytes uploaded
// to two workspaces are two documents.
func (s *DuplicateDetectionService) Detect(ctx context.Context, orgID, hash string) (*DuplicateResult, error) {
	if s.lookup == nil || orgID == "" {
		return &DuplicateResult{IsDuplicate: false}, nil
	}
	doc, err := s.lookup.GetByHashForOrg(ctx, hash, orgID)
	if err != nil {
		if errors.Is(err, appErrors.ErrNotFound) {
			return &DuplicateResult{IsDuplicate: false}, nil
		}
		return nil, err
	}
	if doc == nil {
		return &DuplicateResult{IsDuplicate: false}, nil
	}
	return &DuplicateResult{IsDuplicate: true, Document: doc}, nil
}
