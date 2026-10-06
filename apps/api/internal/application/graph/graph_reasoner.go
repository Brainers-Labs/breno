package graph

import (
	"context"
	"fmt"
	"log/slog"

	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
)

// GraphReasoner answers "how are A and B connected?" over the canonical
// knowledge graph (P4.2 multi-hop reasoning). Paths are found at the
// IDENTITY level — edges between mentions are lifted through canonical_id —
// over currently-valid edges only (valid_to IS NULL, ADR-009 temporal
// semantics). Up to 2 hops; connection-finding treats edges as undirected
// but renders the true direction.
type GraphReasoner struct {
	pg  *postgres.Client
	log *slog.Logger
}

func NewGraphReasoner(pg *postgres.Client, log *slog.Logger) *GraphReasoner {
	return &GraphReasoner{pg: pg, log: log}
}

// canonicalEdges is the reusable CTE: mention-level edges lifted to canonical
// identities, org-scoped, temporally current, and drawn only from documents
// the caller may read ($5 user, $6 roles — access.DocReadPredicate).
var canonicalEdgesCTE = `
	WITH edges AS (
		SELECT DISTINCT
			COALESCE(cf.merged_into, fa.canonical_id) AS from_c,
			COALESCE(ct.merged_into, ta.canonical_id) AS to_c,
			rel.relation_type
		FROM ai_relationships rel
		JOIN ai_entities fa ON fa.id = rel.from_entity_id AND fa.canonical_id IS NOT NULL
		JOIN ai_entities ta ON ta.id = rel.to_entity_id AND ta.canonical_id IS NOT NULL
		LEFT JOIN canonical_entities cf ON cf.id = fa.canonical_id
		LEFT JOIN canonical_entities ct ON ct.id = ta.canonical_id
		JOIN documents d ON d.id = rel.doc_id
		WHERE d.org_id = $1
		  AND d.deleted_at IS NULL
		  AND ` + access.DocReadPredicate("d", 5, 6) + `
		  AND rel.valid_to IS NULL
		  AND fa.canonical_id IS DISTINCT FROM ta.canonical_id
	)`

// FindConnections returns rendered connection paths (≤2 hops) between two
// canonical entities, e.g. "Brainers —[USES]→ PostgreSQL" or
// "Brainers —[USES]→ Docker ←[DEPENDS_ON]— Kubernetes".
func (g *GraphReasoner) FindConnections(ctx context.Context, caller access.Caller, orgID, canonicalA, canonicalB string, limit int) ([]string, error) {
	if limit <= 0 {
		limit = 3
	}
	var paths []string

	// 1-hop, either direction.
	rows, err := g.pg.Pool.Query(ctx, canonicalEdgesCTE+`
		SELECT ca.canonical_name, e.relation_type, cb.canonical_name, (e.from_c = $2) AS forward
		FROM edges e
		JOIN canonical_entities ca ON ca.id = $2
		JOIN canonical_entities cb ON cb.id = $3
		WHERE (e.from_c = $2 AND e.to_c = $3) OR (e.from_c = $3 AND e.to_c = $2)
		LIMIT $4`, orgID, canonicalA, canonicalB, limit, caller.UserArg(), caller.RolesArg())
	if err != nil {
		return nil, fmt.Errorf("graph reasoner: 1-hop: %w", err)
	}
	for rows.Next() {
		var a, rel, b string
		var forward bool
		if rows.Scan(&a, &rel, &b, &forward) == nil {
			if forward {
				paths = append(paths, fmt.Sprintf("%s —[%s]→ %s", a, rel, b))
			} else {
				paths = append(paths, fmt.Sprintf("%s ←[%s]— %s", a, rel, b))
			}
		}
	}
	rows.Close()

	if len(paths) >= limit {
		return paths[:limit], nil
	}

	// 2-hop through a shared neighbor (any edge orientation on both hops).
	rows2, err := g.pg.Pool.Query(ctx, canonicalEdgesCTE+`,
	neighbors AS (
		SELECT to_c AS node, relation_type, true AS fwd FROM edges WHERE from_c = $2
		UNION SELECT from_c, relation_type, false FROM edges WHERE to_c = $2
	),
	neighbors_b AS (
		SELECT to_c AS node, relation_type, true AS fwd FROM edges WHERE from_c = $3
		UNION SELECT from_c, relation_type, false FROM edges WHERE to_c = $3
	)
	SELECT ca.canonical_name, na.relation_type, na.fwd,
	       cm.canonical_name,
	       nb.relation_type, nb.fwd, cb.canonical_name
	FROM neighbors na
	JOIN neighbors_b nb ON na.node = nb.node
	JOIN canonical_entities cm ON cm.id = na.node AND cm.merged_into IS NULL
	JOIN canonical_entities ca ON ca.id = $2
	JOIN canonical_entities cb ON cb.id = $3
	LIMIT $4`, orgID, canonicalA, canonicalB, limit-len(paths), caller.UserArg(), caller.RolesArg())
	if err != nil {
		return paths, nil // 1-hop results still useful
	}
	defer rows2.Close()
	for rows2.Next() {
		var a, relA, mid, relB, b string
		var fwdA, fwdB bool
		if rows2.Scan(&a, &relA, &fwdA, &mid, &relB, &fwdB, &b) == nil {
			seg1 := fmt.Sprintf("%s ←[%s]— %s", a, relA, mid)
			if fwdA {
				seg1 = fmt.Sprintf("%s —[%s]→ %s", a, relA, mid)
			}
			seg2 := fmt.Sprintf(" ←[%s]— %s", relB, b)
			if fwdB {
				seg2 = fmt.Sprintf(" —[%s]→ %s", relB, b)
			}
			// seg2 direction is relative to B; rendered from the midpoint.
			paths = append(paths, seg1+seg2)
		}
	}
	return paths, nil
}
