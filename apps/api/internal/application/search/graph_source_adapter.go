package search

import (
	"context"

	appGraph "company-brain/api/internal/application/graph"
)

// ResolverGraphSource adapts the entity resolver's canonical lookup to the
// orchestrator's GraphSource port.
type ResolverGraphSource struct {
	resolver *appGraph.EntityResolver
}

func NewResolverGraphSource(r *appGraph.EntityResolver) *ResolverGraphSource {
	return &ResolverGraphSource{resolver: r}
}

func (g *ResolverGraphSource) LookupCanonical(ctx context.Context, orgID, term string, limit int) ([]*CanonicalEntityContext, error) {
	rows, err := g.resolver.LookupCanonicalContext(ctx, orgID, term, limit)
	if err != nil {
		return nil, err
	}
	out := make([]*CanonicalEntityContext, 0, len(rows))
	for _, r := range rows {
		out = append(out, &CanonicalEntityContext{
			Name:         r.Name,
			EntityType:   r.EntityType,
			Description:  r.Description,
			MentionCount: r.MentionCount,
			Aliases:      r.Aliases,
		})
	}
	return out, nil
}
