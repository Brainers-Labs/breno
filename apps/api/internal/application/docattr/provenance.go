package docattr

import (
	"context"
	"time"
)

// Provenance is where a synced item came from: the connection that synced
// it and the item's identity, link, author and timestamps at the source.
// The connector content sink sets it on the context of a first ingestion so
// the new documents row records it (DocumentIngestionService.Ingest).
type Provenance struct {
	ConnectionID string
	Provider     string
	ObjectType   string
	ExternalID   string
	// Title is the item's title at the source (overrides the filename).
	Title     string
	SourceURL string
	Author    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type provKey struct{}

// WithProvenance attaches a synced item's provenance to ctx. An item with
// provenance is never merged into another item by content hash: two
// different source items with identical text stay two items.
func WithProvenance(ctx context.Context, p Provenance) context.Context {
	return context.WithValue(ctx, provKey{}, p)
}

// ProvenanceFrom returns the provenance attached to ctx, if any.
func ProvenanceFrom(ctx context.Context) (Provenance, bool) {
	p, ok := ctx.Value(provKey{}).(Provenance)
	return p, ok && p.ConnectionID != "" && p.ExternalID != ""
}
