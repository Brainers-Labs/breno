package graph

import (
	"context"
	"log/slog"
	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/repositories"
)

type ProjectionService struct {
	syncSvc      *SyncService
	entityRepo   repositories.AIEntityRepository
	relationRepo repositories.AIRelationshipRepository
	log          *slog.Logger
}

func NewProjectionService(
	syncSvc *SyncService,
	entityRepo repositories.AIEntityRepository,
	relationRepo repositories.AIRelationshipRepository,
	log *slog.Logger,
) *ProjectionService {
	return &ProjectionService{
		syncSvc:      syncSvc,
		entityRepo:   entityRepo,
		relationRepo: relationRepo,
		log:          log,
	}
}

func (p *ProjectionService) ProjectJob(ctx context.Context, job *entities.ProcessingJob, doc *entities.Document) error {
	p.log.Info("graph projection: starting projection update", "job_id", job.ID, "doc_id", doc.ID)

	// 1. Sync Document
	if err := p.syncSvc.SyncDocument(ctx, doc); err != nil {
		p.log.Error("graph projection: failed to sync document node", "doc_id", doc.ID, "error", err)
		return err
	}

	// 2. Load entities from Postgres
	entitiesList, err := p.entityRepo.ListByDocument(ctx, doc.ID)
	if err != nil {
		p.log.Error("graph projection: failed to list entities", "doc_id", doc.ID, "error", err)
		return err
	}

	// 3. Load relationships from Postgres
	relsList, err := p.relationRepo.ListByDocument(ctx, doc.ID)
	if err != nil {
		p.log.Error("graph projection: failed to list relationships", "doc_id", doc.ID, "error", err)
		return err
	}

	// 4. Sync AI Output to Neo4j (using glm-4-flash and prompt v1.0 version indicators)
	err = p.syncSvc.SyncAIOutput(ctx, job.ID, "glm-4-flash", "v1.0", entitiesList, relsList)
	if err != nil {
		p.log.Error("graph projection: failed to project entities/relationships to neo4j", "job_id", job.ID, "error", err)
		return err
	}

	p.log.Info("graph projection: successfully synced knowledge graph", "job_id", job.ID, "entity_count", len(entitiesList), "relationship_count", len(relsList))
	return nil
}
