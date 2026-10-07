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
	cands  repositories.DocumentDedupeCandidates
	reader DedupeReader
}

func NewDuplicateDetectionService(lookup repositories.DocumentHashLookup) *DuplicateDetectionService {
	s := &DuplicateDetectionService{lookup: lookup}
	if c, ok := lookup.(repositories.DocumentDedupeCandidates); ok {
		s.cands = c
	}
	return s
}

type DuplicateResult struct {
	IsDuplicate bool
	Document    *entities.Document
}

// Detect reports whether orgID already holds a live document with this hash
// that the caller on ctx may be pointed at (see DedupeReader). Documents in
// other workspaces are never considered: the same bytes uploaded to two
// workspaces are two documents.
func (s *DuplicateDetectionService) Detect(ctx context.Context, orgID, hash string) (*DuplicateResult, error) {
	if s.lookup == nil || orgID == "" {
		return &DuplicateResult{IsDuplicate: false}, nil
	}
	var cands []*entities.Document
	if s.cands != nil {
		list, err := s.cands.DedupeCandidatesByHash(ctx, hash, orgID)
		if err != nil {
			return nil, err
		}
		cands = list
	} else {
		doc, err := s.lookup.GetByHashForOrg(ctx, hash, orgID)
		if err != nil && !errors.Is(err, appErrors.ErrNotFound) {
			return nil, err
		}
		if doc != nil {
			cands = []*entities.Document{doc}
		}
	}
	doc, err := firstDedupeMatch(ctx, s.reader, orgID, cands)
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return &DuplicateResult{IsDuplicate: false}, nil
	}
	return &DuplicateResult{IsDuplicate: true, Document: doc}, nil
}
