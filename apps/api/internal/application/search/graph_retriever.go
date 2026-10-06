package search

import (
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/domain/search"
	"company-brain/api/internal/governance/access"
	"context"
)

// EvidenceReadFilter resolves graph evidence ids to the documents the caller
// may read (satisfied by *access.Checker).
type EvidenceReadFilter interface {
	ReadableEvidence(ctx context.Context, caller access.Caller, evidenceIDs []string) (map[string]string, error)
}

type GraphRetriever struct {
	graphRepo repositories.KnowledgeGraphRepository
	access    EvidenceReadFilter
}

// NewGraphRetriever builds the graph arm. A nil filter fails closed: the arm
// returns nothing rather than unfiltered triples.
func NewGraphRetriever(graphRepo repositories.KnowledgeGraphRepository, filter EvidenceReadFilter) *GraphRetriever {
	return &GraphRetriever{graphRepo: graphRepo, access: filter}
}

func (r *GraphRetriever) Retrieve(ctx context.Context, sq *search.StructuredQuery) ([]*search.RetrievalCandidate, error) {
	if len(sq.Entities) == 0 || r.access == nil {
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

	return FilterGraphCandidates(ctx, r.access, callerOf(sq), candidates)
}

// FilterGraphCandidates keeps only triples whose evidence lives in a document
// the caller can read, stamping that document id (so citations resolve).
// Tradeoff: post-filter in Postgres (Neo4j holds no space/label/grant state) — the Cypher LIMIT may under-fill, never leak.
func FilterGraphCandidates(ctx context.Context, filter EvidenceReadFilter, caller access.Caller, candidates []*search.RetrievalCandidate) ([]*search.RetrievalCandidate, error) {
	if len(candidates) == 0 {
		return []*search.RetrievalCandidate{}, nil
	}
	if filter == nil {
		return []*search.RetrievalCandidate{}, nil
	}
	ids := make([]string, 0, len(candidates))
	for _, c := range candidates {
		ids = append(ids, c.ChunkID)
	}
	readable, err := filter.ReadableEvidence(ctx, caller, ids)
	if err != nil {
		return nil, err
	}
	out := make([]*search.RetrievalCandidate, 0, len(candidates))
	for _, c := range candidates {
		if docID, ok := readable[c.ChunkID]; ok {
			c.DocumentID = docID
			out = append(out, c)
		}
	}
	return out, nil
}
