package search

import (
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/domain/search"
	"context"
)

type GraphRetriever struct {
	graphRepo repositories.KnowledgeGraphRepository
}

func NewGraphRetriever(graphRepo repositories.KnowledgeGraphRepository) *GraphRetriever {
	return &GraphRetriever{graphRepo: graphRepo}
}

func (r *GraphRetriever) Retrieve(ctx context.Context, sq *search.StructuredQuery) ([]*search.RetrievalCandidate, error) {
	if len(sq.Entities) == 0 {
		return []*search.RetrievalCandidate{}, nil
	}

	cypher := `
		MATCH (e:Entity)
		WHERE e.canonical_name IN $entities AND e.status = 'ACTIVE' AND e.org_id = $org_id
		MATCH (e)-[r]->(other:Entity)
		WHERE other.org_id = $org_id
		RETURN e.name AS src, type(r) AS rel, other.name AS dest, r.confidence AS conf, r.supporting_evidence AS evidence_ids
		LIMIT $limit
	`
	params := map[string]interface{}{
		"entities": sq.Entities,
		"org_id":   sq.OrgID,
		"limit":    sq.Limit,
	}

	records, err := r.graphRepo.Query(ctx, cypher, params)
	if err != nil {
		return nil, err
	}

	var candidates []*search.RetrievalCandidate
	for _, rec := range records {
		src, _ := rec["src"].(string)
		rel, _ := rec["rel"].(string)
		dest, _ := rec["dest"].(string)
		conf, _ := rec["conf"].(float64)
		evIds, _ := rec["evidence_ids"].([]interface{})

		text := src + " " + rel + " " + dest
		for _, evIDObj := range evIds {
			evID, _ := evIDObj.(string)
			if evID != "" {
				candidates = append(candidates, &search.RetrievalCandidate{
					ChunkID:         evID,
					Text:            text,
					Method:          "GRAPH",
					GraphScore:      conf,
					ConfidenceScore: conf,
					FinalScore:      conf,
				})
			}
		}
	}

	return candidates, nil
}
