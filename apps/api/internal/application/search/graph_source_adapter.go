package search

import (
	"context"

	appGraph "company-brain/api/internal/application/graph"
	"company-brain/api/internal/governance/access"
)

// ResolverGraphSource adapts the entity resolver's canonical lookup to the
// orchestrator's GraphSource port.
type ResolverGraphSource struct {
	resolver *appGraph.EntityResolver
	reasoner *appGraph.GraphReasoner
}

func NewResolverGraphSource(r *appGraph.EntityResolver, gr *appGraph.GraphReasoner) *ResolverGraphSource {
	return &ResolverGraphSource{resolver: r, reasoner: gr}
}

func (g *ResolverGraphSource) Connections(ctx context.Context, orgID, canonicalA, canonicalB string, limit int) ([]string, error) {
	if g.reasoner == nil {
		return nil, nil
	}
	return g.reasoner.FindConnections(ctx, readerFor(ctx, orgID), orgID, canonicalA, canonicalB, limit)
}

func (g *ResolverGraphSource) LookupCanonical(ctx context.Context, orgID, term string, limit int) ([]*CanonicalEntityContext, error) {
	rows, err := g.resolver.LookupCanonicalContext(ctx, readerFor(ctx, orgID), orgID, term, limit)
	if err != nil {
		return nil, err
	}
	out := make([]*CanonicalEntityContext, 0, len(rows))
	for _, r := range rows {
		out = append(out, &CanonicalEntityContext{
			ID:           r.ID,
			Name:         r.Name,
			EntityType:   r.EntityType,
			Description:  r.Description,
			MentionCount: r.MentionCount,
			Aliases:      r.Aliases,
		})
	}
	return out, nil
}

// readerFor is the request's reader scoped to orgID (graph identities and
// paths come only from documents that reader may read).
func readerFor(ctx context.Context, orgID string) access.Caller {
	c := access.FromContext(ctx)
	c.OrgID = orgID
	return c
}
