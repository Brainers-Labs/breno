package provenance

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Source is where a synced item came from, as documents and answer
// citations show it.
type Source struct {
	Provider       string     `json:"provider"`
	ConnectionID   string     `json:"connection_id,omitempty"`
	ConnectionName string     `json:"connection_name,omitempty"`
	URL            string     `json:"url,omitempty"`
	Author         string     `json:"author,omitempty"`
	UpdatedAt      *time.Time `json:"updated_at,omitempty"`
	SyncedAt       *time.Time `json:"synced_at,omitempty"`
	// Syncing: the item is kept in step with its source. False when its
	// connection was removed (items kept) or it was restored after a
	// deletion at the source.
	Syncing bool `json:"syncing"`
}

// Lookup returns the source of each of docIDs that a connection synced
// (items without provenance are absent). Readability is the caller's job:
// pass only ids the caller may read.
func (s *Store) Lookup(ctx context.Context, orgID string, docIDs []string) (map[string]Source, error) {
	out := map[string]Source{}
	ids := make([]string, 0, len(docIDs))
	seen := map[string]bool{}
	for _, id := range docIDs {
		if _, err := uuid.Parse(id); err == nil && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	ctx = scope(ctx, orgID)
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT d.id::text, COALESCE(d.source_provider, c.provider_name, ''), COALESCE(d.connection_id::text, ''),
		       COALESCE(c.name, ''), COALESCE(d.source_url, ''), COALESCE(d.source_author, ''),
		       d.source_updated_at, d.source_synced_at,
		       d.connection_id IS NOT NULL AND c.id IS NOT NULL AND c.deleted_at IS NULL
		         AND COALESCE(d.sync_state, 'synced') = 'synced'
		FROM documents d
		LEFT JOIN connectors c ON c.id = d.connection_id AND c.org_id = d.org_id
		WHERE d.org_id = $1 AND d.id = ANY($2::uuid[])
		  AND (d.connection_id IS NOT NULL OR d.source_provider IS NOT NULL)`, orgID, ids)
	if err != nil {
		return nil, fmt.Errorf("provenance: lookup: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var src Source
		if err := rows.Scan(&id, &src.Provider, &src.ConnectionID, &src.ConnectionName, &src.URL, &src.Author,
			&src.UpdatedAt, &src.SyncedAt, &src.Syncing); err != nil {
			return nil, err
		}
		out[id] = src
	}
	return out, rows.Err()
}
