package graph

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
)

// MergeCandidate is a pending near-duplicate pair awaiting a human decision.
type MergeCandidate struct {
	ID         string    `json:"id"`
	EntityA    string    `json:"entity_a_id"`
	EntityB    string    `json:"entity_b_id"`
	NameA      string    `json:"entity_a"`
	NameB      string    `json:"entity_b"`
	EntityType string    `json:"entity_type"`
	Similarity float64   `json:"similarity"`
	Method     string    `json:"method"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
}

// MergeService lists and decides entity merge candidates (035/037). Approving
// a merge is SOFT: the loser is marked merged_into the survivor, its mentions
// are repointed, and its name becomes an alias — nothing is deleted, so an
// erroneous merge stays reconstructible (ADR-009).
type MergeService struct {
	pg  *postgres.Client
	log *slog.Logger
}

func NewMergeService(pg *postgres.Client, log *slog.Logger) *MergeService {
	return &MergeService{pg: pg, log: log}
}

func (s *MergeService) ListPending(ctx context.Context, orgID string, limit int) ([]*MergeCandidate, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT m.id, m.canonical_a, m.canonical_b, a.canonical_name, b.canonical_name,
		       a.entity_type, m.similarity, m.method, m.status, m.created_at
		FROM entity_merge_candidates m
		JOIN canonical_entities a ON a.id = m.canonical_a
		JOIN canonical_entities b ON b.id = m.canonical_b
		WHERE m.org_id = $1 AND m.status = 'pending'
		ORDER BY m.similarity DESC
		LIMIT $2`, orgID, limit)
	if err != nil {
		return nil, fmt.Errorf("merge service: list pending: %w", err)
	}
	defer rows.Close()

	var out []*MergeCandidate
	for rows.Next() {
		var c MergeCandidate
		if err := rows.Scan(&c.ID, &c.EntityA, &c.EntityB, &c.NameA, &c.NameB,
			&c.EntityType, &c.Similarity, &c.Method, &c.Status, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &c)
	}
	return out, nil
}

// Approve merges the pair: the canonical with more mentions survives.
func (s *MergeService) Approve(ctx context.Context, orgID, candidateID, decidedBy string) error {
	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var a, b string
	if err := tx.QueryRow(ctx, `
		SELECT canonical_a, canonical_b FROM entity_merge_candidates
		WHERE id = $1 AND org_id = $2 AND status = 'pending'
		FOR UPDATE`, candidateID, orgID).Scan(&a, &b); err != nil {
		return fmt.Errorf("merge service: candidate not found or already decided: %w", err)
	}

	// Follow merged_into chains: an earlier approval in the same review pass
	// may have already folded one side (e.g. the Postgres/PostgreSQL family) —
	// merging against a stale loser would double-count its stats.
	resolveChain := func(id string) (string, error) {
		for i := 0; i < 10; i++ { // cycle guard
			var next *string
			if err := tx.QueryRow(ctx, `SELECT merged_into FROM canonical_entities WHERE id = $1`, id).Scan(&next); err != nil {
				return "", err
			}
			if next == nil {
				return id, nil
			}
			id = *next
		}
		return "", fmt.Errorf("merged_into chain too deep for %s", id)
	}
	var err2 error
	if a, err2 = resolveChain(a); err2 != nil {
		return err2
	}
	if b, err2 = resolveChain(b); err2 != nil {
		return err2
	}
	if a == b {
		// Both sides already point at the same survivor — nothing to merge.
		if _, err := tx.Exec(ctx, `
			UPDATE entity_merge_candidates SET status = 'approved', decided_by = NULLIF($2,'')::uuid, decided_at = CURRENT_TIMESTAMP
			WHERE id = $1`, candidateID, decidedBy); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}

	// Survivor = higher mention_count (ties: older row).
	var survivor, loser string
	if err := tx.QueryRow(ctx, `
		SELECT id FROM canonical_entities WHERE id IN ($1, $2)
		ORDER BY mention_count DESC, created_at ASC LIMIT 1`, a, b).Scan(&survivor); err != nil {
		return err
	}
	loser = a
	if survivor == a {
		loser = b
	}

	// 1. Repoint mentions.
	if _, err := tx.Exec(ctx, `UPDATE ai_entities SET canonical_id = $1 WHERE canonical_id = $2`, survivor, loser); err != nil {
		return fmt.Errorf("merge service: repoint mentions: %w", err)
	}
	// 2. Move the loser's aliases (ignore collisions).
	if _, err := tx.Exec(ctx, `
		UPDATE entity_aliases SET canonical_id = $1
		WHERE canonical_id = $2
		  AND normalized_alias NOT IN (SELECT normalized_alias FROM entity_aliases WHERE canonical_id = $1)`,
		survivor, loser); err != nil {
		return fmt.Errorf("merge service: move aliases: %w", err)
	}
	// 3. The loser's own name becomes an alias of the survivor.
	if _, err := tx.Exec(ctx, `
		INSERT INTO entity_aliases (canonical_id, alias, normalized_alias, source)
		SELECT $1, canonical_name, normalized_name, 'human' FROM canonical_entities WHERE id = $2
		ON CONFLICT (canonical_id, normalized_alias) DO NOTHING`, survivor, loser); err != nil {
		return fmt.Errorf("merge service: alias loser name: %w", err)
	}
	// 4. Fold stats into the survivor; soft-mark the loser.
	if _, err := tx.Exec(ctx, `
		UPDATE canonical_entities s SET
			mention_count = s.mention_count + l.mention_count,
			confidence = GREATEST(s.confidence, l.confidence),
			last_seen = GREATEST(s.last_seen, l.last_seen),
			updated_at = CURRENT_TIMESTAMP
		FROM canonical_entities l WHERE s.id = $1 AND l.id = $2`, survivor, loser); err != nil {
		return fmt.Errorf("merge service: fold stats: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE canonical_entities SET merged_into = $1, updated_at = CURRENT_TIMESTAMP
		WHERE id = $2`, survivor, loser); err != nil {
		return fmt.Errorf("merge service: mark merged: %w", err)
	}
	// 5. Decide the candidate.
	if _, err := tx.Exec(ctx, `
		UPDATE entity_merge_candidates SET status = 'approved', decided_by = NULLIF($2,'')::uuid, decided_at = CURRENT_TIMESTAMP
		WHERE id = $1`, candidateID, decidedBy); err != nil {
		return fmt.Errorf("merge service: decide candidate: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.log.Info("canonical merge approved", "candidate", candidateID, "survivor", survivor, "merged", loser)
	return nil
}

func (s *MergeService) Reject(ctx context.Context, orgID, candidateID, decidedBy string) error {
	tag, err := s.pg.Pool.Exec(ctx, `
		UPDATE entity_merge_candidates SET status = 'rejected', decided_by = NULLIF($3,'')::uuid, decided_at = CURRENT_TIMESTAMP
		WHERE id = $1 AND org_id = $2 AND status = 'pending'`, candidateID, orgID, decidedBy)
	if err != nil {
		return fmt.Errorf("merge service: reject: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("merge service: candidate not found or already decided")
	}
	return nil
}
