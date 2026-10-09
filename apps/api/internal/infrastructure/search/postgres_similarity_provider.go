package search

import (
	"context"
	"fmt"
	"strconv"

	"company-brain/api/internal/domain/search"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
)

type PostgresSimilarityProvider struct {
	client *postgres.Client
}

func NewPostgresSimilarityProvider(client *postgres.Client) *PostgresSimilarityProvider {
	return &PostgresSimilarityProvider{client: client}
}

func (p *PostgresSimilarityProvider) ComputeSimilarity(ctx context.Context, queryVector []float64, orgID, userID string, roleIDs []string, filters *search.Filters, limit int) ([]*search.RetrievalCandidate, error) {
	// Chunk-level (034): candidates are passages, not whole documents — the
	// text returned is the matching chunk, which is what the answer prompt
	// should quote. chunk_id remains the evidence id so citations keep
	// resolving through the evidence/provenance chain.
	//
	// Use pgvector's cosine-distance operator (<=>) against the HNSW index.
	// score = 1 - distance recovers cosine similarity, so higher is better,
	// matching the prior contract. Rows are ordered by distance so the index
	// serves the ORDER BY (sublinear vs the old float8[] linear scan).
	// Filters are applied here, in the query, not to the rows it returns: an
	// ANN scan takes the LIMIT nearest vectors overall, so filtering afterwards
	// would ask for "the 10 nearest passages" and then discard the ones outside
	// the space — usually leaving almost nothing, and never the 10 nearest
	// *inside* it. Additive to the read predicate, never a substitute for it.
	filterClause, filterArgs, next := filters.SQLClause("d", 5)

	query := `
		SELECT
			e.id AS chunk_id,
			e.doc_id AS document_id,
			ce.chunk_text AS text,
			1 - (ce.embedding_vec <=> $1::vector) AS score,
			e.confidence_score AS confidence
		FROM evidence_chunk_embeddings ce
		JOIN evidence e ON ce.evidence_id = e.id
		JOIN documents d ON e.doc_id = d.id
		WHERE d.deleted_at IS NULL
		  AND d.org_id = $2
		  AND ce.embedding_vec IS NOT NULL
		  AND ` + access.DocReadPredicate("d", 3, 4) + filterClause + `
		ORDER BY ce.embedding_vec <=> $1::vector
		LIMIT $` + strconv.Itoa(next) + `
	`

	caller := access.Caller{OrgID: orgID, UserID: userID, RoleIDs: roleIDs}
	args := []any{vectorLiteral(queryVector), orgID, caller.UserArg(), caller.RolesArg()}
	args = append(args, filterArgs...)
	args = append(args, limit)
	rows, err := p.client.Pool.Query(ctx, query, args...)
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
