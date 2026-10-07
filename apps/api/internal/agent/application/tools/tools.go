// Package tools gives agents real, org-scoped grounding by querying the
// knowledge base directly. Each tool returns a compact text block suitable for
// augmenting an LLM prompt (deterministic retrieve → ground → generate), so an
// agent's answer is based on the organization's actual documents and graph
// rather than the model's priors.
package tools

import (
	"context"
	"fmt"
	"strings"

	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// significantWords splits a query into lowercased terms >3 chars for lexical
// matching, capped so a long goal doesn't build a huge ANY() array.
func significantWords(q string) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(q), func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9')
	}) {
		if len(w) > 3 && !seen[w] {
			seen[w] = true
			out = append(out, "%"+w+"%")
			if len(out) >= 12 {
				break
			}
		}
	}
	return out
}

// KnowledgeSearch retrieves document evidence snippets matching a query.
type KnowledgeSearch struct{ pg *postgres.Client }

func NewKnowledgeSearch(pg *postgres.Client) *KnowledgeSearch { return &KnowledgeSearch{pg: pg} }

func (t *KnowledgeSearch) Name() string { return "knowledge_search" }

// Gather returns up to `limit` evidence snippets (from ai_relationships, joined
// to documents for org scoping) whose source text matches the query terms.
func (t *KnowledgeSearch) Gather(ctx context.Context, orgID uuid.UUID, query string, limit int) (string, error) {
	terms := significantWords(query)
	if len(terms) == 0 {
		return "", nil
	}
	// The task's caller when pinned on ctx; else anonymous (fail-closed).
	caller := access.FromContext(ctx)
	rows, err := t.pg.Pool.Query(ctx, `
		SELECT DISTINCT r.source_text
		FROM ai_relationships r
		JOIN documents d ON d.id = r.doc_id
		WHERE d.org_id = $1 AND d.deleted_at IS NULL
		  AND `+access.DocReadPredicate("d", 4, 5)+` -- the one read rule (spaces, labels, private)
		  AND r.source_text ILIKE ANY($2::text[])
		ORDER BY 1
		LIMIT $3`, orgID, terms, limit, caller.UserArg(), caller.RolesArg())
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var b strings.Builder
	n := 0
	for rows.Next() {
		var txt string
		if rows.Scan(&txt) == nil && strings.TrimSpace(txt) != "" {
			n++
			fmt.Fprintf(&b, "%d. %s\n", n, strings.TrimSpace(txt))
		}
	}
	return b.String(), nil
}

// GraphSearch retrieves knowledge-graph entities matching a query.
type GraphSearch struct{ pg *postgres.Client }

func NewGraphSearch(pg *postgres.Client) *GraphSearch { return &GraphSearch{pg: pg} }

func (t *GraphSearch) Name() string { return "graph_search" }

// Gather returns up to `limit` canonical entities whose name or description
// matches the query terms.
func (t *GraphSearch) Gather(ctx context.Context, orgID uuid.UUID, query string, limit int) (string, error) {
	terms := significantWords(query)
	if len(terms) == 0 {
		return "", nil
	}
	rows, err := t.pg.Pool.Query(ctx, `
		SELECT canonical_name, entity_type, COALESCE(description,'')
		FROM canonical_entities
		WHERE org_id = $1 AND merged_into IS NULL
		  AND (canonical_name ILIKE ANY($2::text[]) OR description ILIKE ANY($2::text[]))
		ORDER BY mention_count DESC
		LIMIT $3`, orgID, terms, limit)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var name, typ, desc string
		if rows.Scan(&name, &typ, &desc) == nil {
			if desc != "" {
				fmt.Fprintf(&b, "- %s (%s): %s\n", name, typ, desc)
			} else {
				fmt.Fprintf(&b, "- %s (%s)\n", name, typ)
			}
		}
	}
	return b.String(), nil
}

// ListDocuments lists the org's recent documents.
type ListDocuments struct{ pg *postgres.Client }

func NewListDocuments(pg *postgres.Client) *ListDocuments { return &ListDocuments{pg: pg} }

func (t *ListDocuments) Name() string { return "list_documents" }

func (t *ListDocuments) Gather(ctx context.Context, orgID uuid.UUID, _ string, limit int) (string, error) {
	caller := access.FromContext(ctx)
	rows, err := t.pg.Pool.Query(ctx, `
		SELECT d.title, d.status, d.created_at::date
		FROM documents d
		WHERE d.org_id = $1 AND d.deleted_at IS NULL AND `+access.DocReadPredicate("d", 3, 4)+`
		ORDER BY d.created_at DESC
		LIMIT $2`, orgID, limit, caller.UserArg(), caller.RolesArg())
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var title, status, date string
		if rows.Scan(&title, &status, &date) == nil {
			fmt.Fprintf(&b, "- %s [%s] (%s)\n", title, status, date)
		}
	}
	return b.String(), nil
}
