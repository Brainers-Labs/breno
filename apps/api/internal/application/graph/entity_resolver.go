package graph

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
)

// Thresholds for trigram-based near-duplicate handling (P2.2). Conservative
// on purpose: Gate G2 requires ≥90% resolution precision, so anything not
// clearly the same thing goes to the human merge queue instead of auto-merging.
const (
	autoAliasThreshold   = 0.90 // ≥: treat as the same entity, record an alias
	mergeCandidateFloor  = 0.55 // ≥ and < autoAlias: queue for human confirmation
	maxTrigramCandidates = 3
)

var whitespaceRun = regexp.MustCompile(`\s+`)

// EntityResolver maps entity mentions to canonical identities.
//
// Resolution order:
//  1. exact match on normalized name (org + type scoped)
//  2. alias table lookup
//  3. trigram similarity: ≥0.90 auto-aliases onto the match; 0.55–0.90 creates
//     a pending merge candidate and a NEW canonical (never a silent merge)
//  4. no match → new canonical entity
//
// Mentions are never destructively merged — ai_entities keeps full provenance
// and gains only a canonical_id pointer.
type EntityResolver struct {
	pg  *postgres.Client
	log *slog.Logger
}

func NewEntityResolver(pg *postgres.Client, log *slog.Logger) *EntityResolver {
	return &EntityResolver{pg: pg, log: log}
}

// NormalizeEntityName produces the identity key for a surface form: lowered,
// trimmed, whitespace collapsed, common punctuation edges stripped.
func NormalizeEntityName(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	n = whitespaceRun.ReplaceAllString(n, " ")
	n = strings.Trim(n, `"'.,;:()[]{}`)
	return n
}

// Resolve returns the canonical entity id for (org, type, name), creating
// canonicals, aliases, and merge candidates as described above.
func (r *EntityResolver) Resolve(ctx context.Context, orgID, entityType, name, description string, confidence float64) (string, error) {
	norm := NormalizeEntityName(name)
	if norm == "" {
		return "", fmt.Errorf("entity resolver: empty name after normalization")
	}

	// 1. Exact normalized match — the common case; bump usage stats in place.
	var id string
	err := r.pg.Pool.QueryRow(ctx, `
		UPDATE canonical_entities
		SET mention_count = mention_count + 1,
		    last_seen = CURRENT_TIMESTAMP,
		    updated_at = CURRENT_TIMESTAMP,
		    confidence = GREATEST(confidence, $4)
		WHERE org_id = $1 AND entity_type = $2 AND normalized_name = $3
		RETURNING id`, orgID, entityType, norm, confidence).Scan(&id)
	if err == nil {
		return id, nil
	}

	// 2. Alias lookup (org+type scoped through the canonical row).
	err = r.pg.Pool.QueryRow(ctx, `
		SELECT c.id FROM entity_aliases a
		JOIN canonical_entities c ON c.id = a.canonical_id
		WHERE c.org_id = $1 AND c.entity_type = $2 AND a.normalized_alias = $3
		LIMIT 1`, orgID, entityType, norm).Scan(&id)
	if err == nil {
		r.bumpMention(ctx, id, confidence)
		return id, nil
	}

	// 3. Trigram near-duplicates among same-type canonicals.
	type cand struct {
		id  string
		sim float64
	}
	var cands []cand
	rows, err := r.pg.Pool.Query(ctx, `
		SELECT id, similarity(normalized_name, $3) AS sim
		FROM canonical_entities
		WHERE org_id = $1 AND entity_type = $2
		  AND similarity(normalized_name, $3) >= $4
		ORDER BY sim DESC
		LIMIT $5`, orgID, entityType, norm, mergeCandidateFloor, maxTrigramCandidates)
	if err == nil {
		for rows.Next() {
			var c cand
			if rows.Scan(&c.id, &c.sim) == nil {
				cands = append(cands, c)
			}
		}
		rows.Close()
	}

	if len(cands) > 0 && cands[0].sim >= autoAliasThreshold {
		// Same thing, different surface form — record the alias and resolve.
		_, _ = r.pg.Pool.Exec(ctx, `
			INSERT INTO entity_aliases (canonical_id, alias, normalized_alias, source)
			VALUES ($1, $2, $3, 'auto')
			ON CONFLICT (canonical_id, normalized_alias) DO NOTHING`,
			cands[0].id, name, norm)
		r.bumpMention(ctx, cands[0].id, confidence)
		return cands[0].id, nil
	}

	// 4. New canonical. ON CONFLICT handles concurrent extraction races.
	err = r.pg.Pool.QueryRow(ctx, `
		INSERT INTO canonical_entities (org_id, entity_type, canonical_name, normalized_name, description, confidence)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (org_id, entity_type, normalized_name) DO UPDATE
			SET mention_count = canonical_entities.mention_count + 1,
			    last_seen = CURRENT_TIMESTAMP
		RETURNING id`, orgID, entityType, name, norm, description, confidence).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("entity resolver: create canonical: %w", err)
	}

	// Ambiguous near-matches go to the human queue — visible, never silent.
	for _, c := range cands {
		if c.sim < autoAliasThreshold {
			a, b := id, c.id
			if a > b {
				a, b = b, a // stable pair ordering for the UNIQUE constraint
			}
			_, _ = r.pg.Pool.Exec(ctx, `
				INSERT INTO entity_merge_candidates (org_id, canonical_a, canonical_b, similarity, method)
				VALUES ($1, $2, $3, $4, 'trigram')
				ON CONFLICT (canonical_a, canonical_b) DO NOTHING`,
				orgID, a, b, c.sim)
		}
	}

	return id, nil
}

// CanonicalLookup is the context-section view of a canonical identity.
type CanonicalLookup struct {
	ID           string
	Name         string
	EntityType   string
	Description  string
	MentionCount int
	Aliases      []string
}

// LookupCanonicalContext finds active canonical entities matching a term
// (name, alias, or trigram similarity), for the answer-context graph section.
// Only identities mentioned in at least one document the caller may read are
// returned (access.DocReadPredicate) — an entity known solely from a
// restricted or confidential document stays invisible.
func (r *EntityResolver) LookupCanonicalContext(ctx context.Context, caller access.Caller, orgID, term string, limit int) ([]*CanonicalLookup, error) {
	norm := NormalizeEntityName(term)
	if norm == "" {
		return nil, nil
	}
	rows, err := r.pg.Pool.Query(ctx, `
		SELECT c.id, c.canonical_name, c.entity_type, coalesce(c.description,''), c.mention_count,
		       coalesce((SELECT array_agg(a.alias) FROM entity_aliases a WHERE a.canonical_id = c.id), '{}')
		FROM canonical_entities c
		WHERE c.org_id = $1
		  AND c.merged_into IS NULL
		  AND (c.normalized_name = $2
		       OR EXISTS (SELECT 1 FROM entity_aliases a WHERE a.canonical_id = c.id AND a.normalized_alias = $2)
		       OR similarity(c.normalized_name, $2) >= 0.60)
		  AND EXISTS (SELECT 1 FROM ai_entities m
		              JOIN documents d ON d.id = m.doc_id
		              WHERE (m.canonical_id = c.id
		                     OR m.canonical_id IN (SELECT mc.id FROM canonical_entities mc WHERE mc.merged_into = c.id))
		                AND d.org_id = c.org_id AND d.deleted_at IS NULL
		                AND `+access.DocReadPredicate("d", 4, 5)+`)
		ORDER BY c.mention_count DESC
		LIMIT $3`, orgID, norm, limit, caller.UserArg(), caller.RolesArg())
	if err != nil {
		return nil, fmt.Errorf("canonical lookup: %w", err)
	}
	defer rows.Close()

	var out []*CanonicalLookup
	for rows.Next() {
		var l CanonicalLookup
		if err := rows.Scan(&l.ID, &l.Name, &l.EntityType, &l.Description, &l.MentionCount, &l.Aliases); err != nil {
			return nil, err
		}
		out = append(out, &l)
	}
	return out, nil
}

func (r *EntityResolver) bumpMention(ctx context.Context, canonicalID string, confidence float64) {
	_, _ = r.pg.Pool.Exec(ctx, `
		UPDATE canonical_entities
		SET mention_count = mention_count + 1,
		    last_seen = CURRENT_TIMESTAMP,
		    confidence = GREATEST(confidence, $2)
		WHERE id = $1`, canonicalID, confidence)
}
