package search

import (
	"company-brain/api/internal/domain/search"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
	"context"
	"fmt"
)

type KeywordRetriever struct {
	client *postgres.Client
}

func NewKeywordRetriever(client *postgres.Client) *KeywordRetriever {
	return &KeywordRetriever{client: client}
}

func (r *KeywordRetriever) Retrieve(ctx context.Context, sq *search.StructuredQuery) ([]*search.RetrievalCandidate, error) {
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
		  AND (e.extracted_text ILIKE $2 OR d.title ILIKE $2)
		  AND ` + access.DocReadPredicate("d", 4, 5) + `
		LIMIT $3
	`
	searchTerm := "%" + sq.OriginalQuery + "%"
	caller := callerOf(sq)
	rows, err := r.client.Pool.Query(ctx, query, sq.OrgID, searchTerm, sq.Limit, caller.UserArg(), caller.RolesArg())
	if err != nil {
		return nil, fmt.Errorf("failed keyword retrieval: %w", err)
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
			Method:          "KEYWORD",
			KeywordScore:    0.80,
			ConfidenceScore: confidence,
			FinalScore:      0.80,
		})
	}
	return candidates, nil
}
