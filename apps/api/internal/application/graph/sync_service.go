package graph

import (
	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/graph"
	"context"
	"time"
)

type SyncService struct {
	repo graph.Repository
}

func NewSyncService(repo graph.Repository) *SyncService {
	return &SyncService{repo: repo}
}

func (s *SyncService) SyncDocument(ctx context.Context, doc *entities.Document) error {
	return s.repo.SyncDocument(ctx, doc)
}

func (s *SyncService) SyncAIOutput(ctx context.Context, runID string, model string, prompt string, entities []*entities.AIEntity, rels []*entities.AIRelationship) error {
	version := &graph.ProjectionVersion{
		ProjectionID:    runID,
		ProcessingRunID: runID,
		ModelVersion:    model,
		PromptVersion:   prompt,
		Timestamp:       time.Now(),
	}

	if err := s.repo.SyncEntities(ctx, version, entities); err != nil {
		return err
	}
	return s.repo.SyncRelationships(ctx, version, rels)
}
