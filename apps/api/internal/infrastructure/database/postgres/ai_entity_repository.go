package postgres

import (
	"context"
	"fmt"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/repositories"
)

const (
	aiEntityInsert = `
		INSERT INTO ai_entities
		  (id, doc_id, job_id, entity_type, name, description, confidence_score, source_text, chunk_id, metadata, created_at, canonical_id, sensitivity)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,NULLIF($12,'')::uuid, COALESCE($13,'internal'));
	`
	// description, source_text and chunk_id are nullable and the entity fields
	// that receive them are plain strings, so an extraction that left one unset
	// would fail the scan rather than read as empty. COALESCE keeps a sparse
	// entity readable — the export walks every entity of every item, and one
	// missing description must not sink the whole archive.
	aiEntityListByDoc = `
		SELECT id, doc_id, job_id, entity_type, name, COALESCE(description,''),
		       confidence_score, COALESCE(source_text,''), COALESCE(chunk_id,''),
		       COALESCE(metadata::text,''), created_at, COALESCE(sensitivity,'internal')
		FROM ai_entities WHERE doc_id = $1 ORDER BY created_at ASC;
	`
	aiEntityListByJob = `
		SELECT id, doc_id, job_id, entity_type, name, COALESCE(description,''),
		       confidence_score, COALESCE(source_text,''), COALESCE(chunk_id,''),
		       COALESCE(metadata::text,''), created_at, COALESCE(sensitivity,'internal')
		FROM ai_entities WHERE job_id = $1 ORDER BY created_at ASC;
	`
	aiEntityDeleteByDoc   = `DELETE FROM ai_entities WHERE doc_id = $1;`
	aiEntityCountsForDocs = `
		SELECT doc_id, COUNT(*)
		FROM ai_entities
		WHERE doc_id = ANY($1)
		GROUP BY doc_id;
	`
)

type AIEntityRepositoryImpl struct {
	client *Client
}

func NewAIEntityRepository(client *Client) repositories.AIEntityRepository {
	return &AIEntityRepositoryImpl{client: client}
}

func (r *AIEntityRepositoryImpl) Create(ctx context.Context, e *entities.AIEntity) error {
	sens := e.Sensitivity
	if sens == "" {
		sens = "internal"
	}
	_, err := r.client.Pool.Exec(ctx, aiEntityInsert,
		e.ID, e.DocID, e.JobID, e.EntityType, e.Name, e.Description,
		e.ConfidenceScore, e.SourceText, e.ChunkID, e.Metadata, e.CreatedAt, e.CanonicalID, sens,
	)
	if err != nil {
		return fmt.Errorf("failed to insert ai_entity: %w", err)
	}
	return nil
}

func (r *AIEntityRepositoryImpl) ListByDocument(ctx context.Context, docID string) ([]*entities.AIEntity, error) {
	rows, err := r.client.Pool.Query(ctx, aiEntityListByDoc, docID)
	if err != nil {
		return nil, fmt.Errorf("failed to query ai_entities by doc: %w", err)
	}
	defer rows.Close()
	return scanEntities(rows)
}

func (r *AIEntityRepositoryImpl) ListByJob(ctx context.Context, jobID string) ([]*entities.AIEntity, error) {
	rows, err := r.client.Pool.Query(ctx, aiEntityListByJob, jobID)
	if err != nil {
		return nil, fmt.Errorf("failed to query ai_entities by job: %w", err)
	}
	defer rows.Close()
	return scanEntities(rows)
}

func (r *AIEntityRepositoryImpl) DeleteByDocument(ctx context.Context, docID string) error {
	_, err := r.client.Pool.Exec(ctx, aiEntityDeleteByDoc, docID)
	return err
}

func (r *AIEntityRepositoryImpl) CountsForDocs(ctx context.Context, docIDs []string) (map[string]int, error) {
	out := make(map[string]int, len(docIDs))
	if len(docIDs) == 0 {
		return out, nil
	}

	rows, err := r.client.Pool.Query(ctx, aiEntityCountsForDocs, docIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch entity counts: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var docID string
		var count int
		if err := rows.Scan(&docID, &count); err != nil {
			return nil, fmt.Errorf("failed to scan entity count: %w", err)
		}
		out[docID] = count
	}
	return out, rows.Err()
}

func scanEntities(rows interface {
	Next() bool
	Scan(...interface{}) error
}) ([]*entities.AIEntity, error) {
	var result []*entities.AIEntity
	for rows.Next() {
		var e entities.AIEntity
		if err := rows.Scan(&e.ID, &e.DocID, &e.JobID, &e.EntityType, &e.Name, &e.Description,
			&e.ConfidenceScore, &e.SourceText, &e.ChunkID, &e.Metadata, &e.CreatedAt, &e.Sensitivity); err != nil {
			return nil, err
		}
		result = append(result, &e)
	}
	return result, nil
}
