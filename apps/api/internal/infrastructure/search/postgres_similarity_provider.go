package search

import (
	"company-brain/api/internal/domain/search"
	"company-brain/api/internal/infrastructure/database/postgres"
	"context"
	"fmt"
)

type PostgresSimilarityProvider struct {
	client *postgres.Client
}

func NewPostgresSimilarityProvider(client *postgres.Client) *PostgresSimilarityProvider {
	return &PostgresSimilarityProvider{client: client}
}

func (p *PostgresSimilarityProvider) ComputeSimilarity(ctx context.Context, queryVector []float64, orgID string, limit int) ([]*search.RetrievalCandidate, error) {
	query := `
		SELECT
			e.id AS chunk_id,
			e.doc_id AS document_id,
			e.extracted_text AS text,
			cosine_similarity(ee.embedding, $1) AS score,
			e.confidence_score AS confidence
		FROM evidence_embeddings ee
		JOIN evidence e ON ee.evidence_id = e.id
		JOIN documents d ON e.doc_id = d.id
		WHERE d.deleted_at IS NULL
		  AND d.org_id = $2
		ORDER BY score DESC
		LIMIT $3
	`

	rows, err := p.client.Pool.Query(ctx, query, queryVector, orgID, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to compute similarity: %w", err)
	}
	defer rows.Close()

	var candidates []*search.RetrievalCandidate
	for rows.Next() {
		var chunkID, docID, text string
		var score, confidence float64
		if err := rows.Scan(&chunkID, &docID, &text, &score, &confidence); err != nil {
			return nil, err
		}

		candidates = append(candidates, &search.RetrievalCandidate{
			ChunkID:         chunkID,
			DocumentID:      docID,
			Text:            text,
			Method:          "SEMANTIC",
			SemanticScore:   score,
			ConfidenceScore: confidence,
			FinalScore:      score,
		})
	}

	return candidates, nil
}
