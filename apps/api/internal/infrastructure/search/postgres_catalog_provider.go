package search

import (
	"context"
	"fmt"
	"strings"
	"time"

	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
)

// catalogMaxItems bounds the listing: newest first, enough to describe a
// personal library, small enough to respect catalogBudgetTokens.
const catalogMaxItems = 40

// catalogHeadlineMax truncates each item's summary headline so one verbose
// brief can't eat the whole section.
const catalogHeadlineMax = 140

// PostgresCatalogProvider builds the LIBRARY CATALOG context section — the
// org's saved items as titles + one-line summaries. It satisfies
// application/search.CatalogProvider.
type PostgresCatalogProvider struct {
	client *postgres.Client
}

func NewPostgresCatalogProvider(client *postgres.Client) *PostgresCatalogProvider {
	return &PostgresCatalogProvider{client: client}
}

// CatalogSection lists only documents the request's reader may read
// (access.FromContext) — titles and summaries are knowledge too.
func (p *PostgresCatalogProvider) CatalogSection(ctx context.Context, orgID string) (string, int) {
	caller := access.FromContext(ctx)
	rows, err := p.client.Pool.Query(ctx, `
		SELECT d.title, COALESCE(a.summary, ''), d.tags, d.created_at
		FROM documents d
		LEFT JOIN ai_analysis_results a ON a.doc_id = d.id
		WHERE d.org_id = $1 AND d.deleted_at IS NULL
		  AND `+access.DocReadPredicate("d", 3, 4)+`
		ORDER BY d.created_at DESC
		LIMIT $2`, orgID, catalogMaxItems, caller.UserArg(), caller.RolesArg())
	if err != nil {
		// Degrade to no catalog — the ask still runs on retrieval alone.
		return "", 0
	}
	defer rows.Close()

	var b strings.Builder
	count := 0
	for rows.Next() {
		var title, summary string
		var tags []string
		var createdAt time.Time
		if err := rows.Scan(&title, &summary, &tags, &createdAt); err != nil {
			continue
		}
		line := "- " + title
		if headline := summaryHeadline(summary); headline != "" {
			line += " — " + headline
		}
		meta := "saved " + createdAt.Format("2006-01-02")
		if len(tags) > 0 {
			meta = "tags: " + strings.Join(tags, ", ") + "; " + meta
		}
		b.WriteString(line + " (" + meta + ")\n")
		count++
	}
	if count == 0 {
		return "", 0
	}

	section := fmt.Sprintf(
		"LIBRARY CATALOG — the complete list of the %d most recent items saved in this knowledge base, newest first. Use this to answer questions about what the library contains; anything deeper than these one-line summaries must come from the evidence below.\n%s",
		count, b.String())
	return section, count
}

// summaryHeadline reduces a stored brief (title line, blank line, body) to
// its first non-empty line, truncated.
func summaryHeadline(summary string) string {
	for _, line := range strings.Split(summary, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(line, "-*# "))
		if line != "" {
			if len(line) > catalogHeadlineMax {
				return line[:catalogHeadlineMax] + "…"
			}
			return line
		}
	}
	return ""
}
