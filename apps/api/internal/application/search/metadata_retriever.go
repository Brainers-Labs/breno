package search

import (
	"company-brain/api/internal/domain/search"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
	"context"
	"fmt"
)

type MetadataRetriever struct {
	client *postgres.Client
}

func NewMetadataRetriever(client *postgres.Client) *MetadataRetriever {
	return &MetadataRetriever{client: client}
}

func (r *MetadataRetriever) Retrieve(ctx context.Context, sq *search.StructuredQuery) ([]*search.RetrievalCandidate, error) {
	if len(sq.Filters) == 0 {
		return []*search.RetrievalCandidate{}, nil
	}

	query := `
		SELECT
			e.id AS chunk_id,
			e.doc_id AS document_id,
			e.extracted_text AS text,
			e.confidence_score AS confidence
		FROM evidence e
		JOIN documents d ON e.doc_id = d.id
		WHERE d.deleted_at IS NULL
		  AND d.org_id = $1
	`

	args := []interface{}{sq.OrgID}
	idx := 2
	for k, v := range sq.Filters {
		// Filter keys are bound as parameters, never interpolated, to prevent SQL injection.
		query += fmt.Sprintf(" AND e.metadata->>($%d::text) = $%d", idx, idx+1)
		args = append(args, k, v)
		idx += 2
	}
	caller := callerOf(sq)
	query += " AND " + access.DocReadPredicate("d", idx, idx+1)
	args = append(args, caller.UserArg(), caller.RolesArg())
	idx += 2

	query += fmt.Sprintf(" LIMIT $%d", idx)
	args = append(args, sq.Limit)

	rows, err := r.client.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed metadata filtering retrieval: %w", err)
	}
	defer rows.Close()

	var candidates []*search.RetrievalCandidate
	for rows.Next() {
		var chunkID, docID, text string
		var confidence float64
		if err := rows.Scan(&chunkID, &docID, &text, &confidence); err != nil {
			return nil, err
		}

		candidates = append(candidates, &search.RetrievalCandidate{
			ChunkID:         chunkID,
			DocumentID:      docID,
			Text:            text,
			Method:          "METADATA",
			ConfidenceScore: confidence,
			FinalScore:      0.70,
		})
	}

	return candidates, nil
}
