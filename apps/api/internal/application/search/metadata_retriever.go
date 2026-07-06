package search

import (
	"context"
	"fmt"
	"company-brain/api/internal/domain/search"
	"company-brain/api/internal/infrastructure/database/postgres"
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
	`

	var args []interface{}
	idx := 1
	for k, v := range sq.Filters {
		query += fmt.Sprintf(" AND d.metadata->>'%s' = $%d", k, idx)
		args = append(args, v)
		idx++
	}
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
