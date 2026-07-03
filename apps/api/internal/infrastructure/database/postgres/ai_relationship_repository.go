package postgres

import (
	"context"
	"fmt"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/repositories"
)

const (
	aiRelInsert = `
		INSERT INTO ai_relationships
		  (id, doc_id, job_id, from_entity_id, to_entity_id, relation_type,
		   confidence_score, source_text, chunk_id, metadata, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11);
	`
	aiRelListByDoc = `
		SELECT id, doc_id, job_id, from_entity_id, to_entity_id, relation_type,
		       confidence_score, source_text, chunk_id, metadata::text, created_at
		FROM ai_relationships WHERE doc_id = $1 ORDER BY created_at ASC;
	`
	aiRelDeleteByDoc = `DELETE FROM ai_relationships WHERE doc_id = $1;`
)

type AIRelationshipRepositoryImpl struct {
	client *Client
}

func NewAIRelationshipRepository(client *Client) repositories.AIRelationshipRepository {
	return &AIRelationshipRepositoryImpl{client: client}
}

func (r *AIRelationshipRepositoryImpl) Create(ctx context.Context, rel *entities.AIRelationship) error {
	_, err := r.client.Pool.Exec(ctx, aiRelInsert,
		rel.ID, rel.DocID, rel.JobID, rel.FromEntityID, rel.ToEntityID, rel.RelationType,
		rel.ConfidenceScore, rel.SourceText, rel.ChunkID, rel.Metadata, rel.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to insert ai_relationship: %w", err)
	}
	return nil
}

func (r *AIRelationshipRepositoryImpl) ListByDocument(ctx context.Context, docID string) ([]*entities.AIRelationship, error) {
	rows, err := r.client.Pool.Query(ctx, aiRelListByDoc, docID)
	if err != nil {
		return nil, fmt.Errorf("failed to query ai_relationships: %w", err)
	}
	defer rows.Close()

	var result []*entities.AIRelationship
	for rows.Next() {
		var rel entities.AIRelationship
		if err := rows.Scan(&rel.ID, &rel.DocID, &rel.JobID, &rel.FromEntityID, &rel.ToEntityID,
			&rel.RelationType, &rel.ConfidenceScore, &rel.SourceText, &rel.ChunkID, &rel.Metadata, &rel.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, &rel)
	}
	return result, nil
}

func (r *AIRelationshipRepositoryImpl) DeleteByDocument(ctx context.Context, docID string) error {
	_, err := r.client.Pool.Exec(ctx, aiRelDeleteByDoc, docID)
	return err
}
