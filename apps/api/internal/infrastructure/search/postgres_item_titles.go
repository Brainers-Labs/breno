package search

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
)

// PostgresItemTitles resolves document ids to titles for search results.
//
// A passage on its own is not a citable result — the reader needs to know which
// item it came from — but the retrieval arms return evidence rows, which carry
// no title. This is the one place that gap is filled.
type PostgresItemTitles struct {
	client *postgres.Client
}

func NewPostgresItemTitles(client *postgres.Client) *PostgresItemTitles {
	return &PostgresItemTitles{client: client}
}

// TitlesByIDs returns the title of every id the caller may read. Ids that are
// unknown, deleted, not in the caller's workspace or not readable are simply
// absent from the map; the caller renders what it has. The read rule is applied
// here even though the arms already applied it, because this method takes ids
// from the request path and must hold on its own.
func (p *PostgresItemTitles) TitlesByIDs(ctx context.Context, caller access.Caller, ids []string) (map[string]string, error) {
	out := map[string]string{}
	valid := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if _, err := uuid.Parse(id); err == nil && !seen[id] {
			seen[id] = true
			valid = append(valid, id)
		}
	}
	if len(valid) == 0 {
		return out, nil
	}

	rows, err := p.client.Pool.Query(ctx, `
		SELECT d.id::text, d.title
		FROM documents d
		WHERE d.id = ANY($1::uuid[]) AND d.org_id = $2::uuid AND d.deleted_at IS NULL
		  AND `+access.DocReadPredicate("d", 3, 4),
		valid, caller.OrgID, caller.UserArg(), caller.RolesArg())
	if err != nil {
		return nil, fmt.Errorf("search: item titles: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id, title string
		if err := rows.Scan(&id, &title); err != nil {
			return nil, err
		}
		out[id] = title
	}
	return out, rows.Err()
}
