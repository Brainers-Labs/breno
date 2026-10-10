package search

import (
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/domain/search"
	"company-brain/api/internal/governance/access"
	"context"
)

// EvidenceReadFilter resolves graph evidence ids to the documents the caller
// may read (satisfied by *access.Checker). It takes the caller's filters
// because Neo4j holds no space, label-grant or tag state: the document a triple
// resolves to is the only place a filter can be evaluated, and a triple whose
// document a filter excluded must be dropped like any other irrelevant row.
type EvidenceReadFilter interface {
	ReadableEvidence(ctx context.Context, caller access.Caller, evidenceIDs []string, filters *search.Filters) (map[string]string, error)
}

// graphOverFetch is how many triples the arm asks Neo4j for per result it
// wants. The read rule and the filters are applied afterwards in Postgres, so a
// Cypher-side LIMIT of exactly K under-fills whenever any of the first K triples
// belongs to a document the caller cannot read or filtered out — the common
// case in a workspace with restricted spaces. Over-fetching costs one query and
// turns "usually short" into "short only when the corpus is".
const graphOverFetch = 4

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
		// The LIMIT here is an over-fetch, not the result size: the arm trims to
		// sq.Limit after the read rule and the filters have run (FilterGraphCandidates).
		"limit": sq.Limit * graphOverFetch,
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

	return FilterGraphCandidates(ctx, r.access, callerOf(sq), candidates, sq.Filters, sq.Limit)
}

// FilterGraphCandidates keeps only triples whose evidence lives in a document
// the caller can read and that their filters admit, stamping the document id (so
// citations resolve). Tradeoff: resolved in Postgres, because Neo4j holds no
// space/label/grant state — so the Cypher LIMIT is an over-fetch and this is
// where the real top-K is cut, after filtering rather than before it.
func FilterGraphCandidates(ctx context.Context, filter EvidenceReadFilter, caller access.Caller, candidates []*search.RetrievalCandidate, filters *search.Filters, limit int) ([]*search.RetrievalCandidate, error) {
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
	readable, err := filter.ReadableEvidence(ctx, caller, ids, filters)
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
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
