package search

import (
	"company-brain/api/internal/domain/search"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
	"context"
	"fmt"
	"strings"
)

type ContextBuilder struct {
	client *postgres.Client
}

func NewContextBuilder(client *postgres.Client) *ContextBuilder {
	return &ContextBuilder{client: client}
}

func (b *ContextBuilder) BuildContext(ctx context.Context, orgID string, candidates []*search.RetrievalCandidate, tokenBudget int) (string, []*search.RetrievalCandidate, error) {
	if len(candidates) == 0 {
		return "", nil, nil
	}

	docIDs := make([]string, 0, len(candidates))
	seen := make(map[string]struct{}, len(candidates))
	for _, c := range candidates {
		if c.DocumentID == "" {
			continue
		}
		if _, ok := seen[c.DocumentID]; !ok {
			seen[c.DocumentID] = struct{}{}
			docIDs = append(docIDs, c.DocumentID)
		}
	}

	// Citation gate: the last seam before the prompt. Only candidates whose
	// document the caller may read (access.DocReadPredicate) are ever placed
	// in context or cited — whatever any upstream arm returned. A candidate
	// without a document id cannot be checked and is dropped (fail closed).
	caller := access.FromContext(ctx)
	caller.OrgID = orgID
	docTypes := make(map[string]string, len(docIDs))
	if len(docIDs) > 0 {
		query := `
			SELECT d.id::text, COALESCE(d.capture_metadata->>'type', 'OTHER')
			FROM documents d
			WHERE d.id::text = ANY($1) AND d.org_id = $2 AND d.deleted_at IS NULL
			  AND ` + access.DocReadPredicate("d", 3, 4)
		rows, err := b.client.Pool.Query(ctx, query, docIDs, orgID, caller.UserArg(), caller.RolesArg())
		if err != nil {
			return "", nil, fmt.Errorf("context access gate: %w", err)
		}
		for rows.Next() {
			var id, docType string
			if rows.Scan(&id, &docType) == nil {
				docTypes[id] = strings.ToUpper(docType)
			}
		}
		rows.Close()
	}
	readable := candidates[:0:0]
	for _, c := range candidates {
		if _, ok := docTypes[c.DocumentID]; ok {
			readable = append(readable, c)
		}
	}
	candidates = readable

	typeMapping := make(map[string]string, len(candidates))
	for _, c := range candidates {
		if t, ok := docTypes[c.DocumentID]; ok {
			typeMapping[c.ChunkID] = t
		} else {
			typeMapping[c.ChunkID] = "OTHER"
		}
	}

	getTypePriority := func(docType string) int {
		switch docType {
		case "EVIDENCE":
			return 1
		case "POLICY":
			return 2
		case "PROCESS":
			return 3
		case "MEETING":
			return 4
		default:
			return 5
		}
	}

	sorted := make([]*search.RetrievalCandidate, len(candidates))
	copy(sorted, candidates)

	for i := 0; i < len(sorted)-1; i++ {
		for j := i + 1; j < len(sorted); j++ {
			p1 := getTypePriority(typeMapping[sorted[i].ChunkID])
			p2 := getTypePriority(typeMapping[sorted[j].ChunkID])
			if p1 > p2 || (p1 == p2 && sorted[i].FinalScore < sorted[j].FinalScore) {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}

	var sb strings.Builder
	var included []*search.RetrievalCandidate
	totalTokens := 0

	for _, c := range sorted {
		chunkTokens := len(c.Text) / 4
		if totalTokens+chunkTokens > tokenBudget {
			continue
		}

		sb.WriteString("=== CITATION: [Chunk ID: ")
		sb.WriteString(c.ChunkID)
		sb.WriteString("] ===\n")
		sb.WriteString(c.Text)
		sb.WriteString("\n\n")

		included = append(included, c)
		totalTokens += chunkTokens
	}

	return sb.String(), included, nil
}
