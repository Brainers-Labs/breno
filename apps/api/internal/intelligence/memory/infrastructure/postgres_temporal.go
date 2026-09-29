package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/intelligence/memory/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var _ domain.TemporalRepository = (*PostgresMemoryRepository)(nil)

const recordColumns = `id, org_id, workspace_id, owner_id, source, sensitivity, permissions, scope, COALESCE(category, 'what_i_know'),
	layer, key, value, status, confidence, corroboration,
	freshness, authority, recency, usage_count, conflict_score, decay_score,
	provenance, expires_at, last_accessed_at, created_at, updated_at,
	COALESCE(valid_from, created_at), valid_until, COALESCE(observed_at, created_at), supersedes, superseded_by, verification`

type recordScanner interface{ Scan(dest ...any) error }

func scanRecord(row recordScanner) (*domain.MemoryRecord, error) {
	var rec domain.MemoryRecord
	var provBytes []byte
	if err := row.Scan(
		&rec.ID, &rec.OrgID, &rec.WorkspaceID, &rec.OwnerID, &rec.Source, &rec.Sensitivity, &rec.Permissions, &rec.Scope, &rec.Category,
		&rec.Layer, &rec.Key, &rec.Value, &rec.Status, &rec.Confidence, &rec.Corroboration,
		&rec.Freshness, &rec.Authority, &rec.Recency, &rec.UsageCount, &rec.ConflictScore, &rec.DecayScore,
		&provBytes, &rec.ExpiresAt, &rec.LastAccessedAt, &rec.CreatedAt, &rec.UpdatedAt,
		&rec.ValidFrom, &rec.ValidUntil, &rec.ObservedAt, &rec.Supersedes, &rec.SupersededBy, &rec.Verification,
	); err != nil {
		return nil, err
	}
	_ = json.Unmarshal(provBytes, &rec.Provenance)
	return &rec, nil
}

func scanRecords(rows pgx.Rows) ([]*domain.MemoryRecord, error) {
	defer rows.Close()
	var out []*domain.MemoryRecord
	for rows.Next() {
		rec, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// SupersedeRecord replaces old with next in one transaction; see
// domain.TemporalRepository.
func (r *PostgresMemoryRepository) SupersedeRecord(ctx context.Context, old, next *domain.MemoryRecord) error {
	ctx = postgres.ScopeToOrg(ctx, old.OrgID)
	if next.ValidFrom.IsZero() {
		next.ValidFrom = time.Now()
	}
	if next.ValidFrom.Before(old.ValidFrom) {
		return domain.ErrInvalidValidity
	}
	next.Supersedes = &old.ID
	next.Key = old.Key
	next.Layer = old.Layer

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	vis, visArgs := visibleClause(ctx, 4)
	tag, err := tx.Exec(ctx, `UPDATE memory_records
		SET key = key || '@' || id::text, status = 'Superseded', valid_until = $3, updated_at = NOW()
		WHERE org_id = $1 AND id = $2 AND status <> 'Superseded'`+vis,
		append([]any{old.OrgID, old.ID, next.ValidFrom}, visArgs...)...)
	if err != nil {
		return fmt.Errorf("retire previous version: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrStaleVersion
	}
	args, err := recordArgs(next)
	if err != nil {
		return err
	}
	if tag, err = tx.Exec(ctx, recordUpsertSQL, args...); err != nil {
		return fmt.Errorf("save new version: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotVisible
	}
	if _, err := tx.Exec(ctx, `UPDATE memory_records SET superseded_by = $3 WHERE org_id = $1 AND id = $2`,
		old.OrgID, old.ID, next.ID); err != nil {
		return fmt.Errorf("link versions: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	until := next.ValidFrom
	old.Status, old.ValidUntil, old.SupersededBy = domain.StatusSuperseded, &until, &next.ID
	old.Key = old.Key + "@" + old.ID.String()
	return nil
}

func (r *PostgresMemoryRepository) ListVersions(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, key string) ([]*domain.MemoryRecord, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	key = domain.BaseKey(key)
	vis, visArgs := visibleClause(ctx, 5)
	rows, err := r.db.Query(ctx, `SELECT `+recordColumns+` FROM memory_records
		WHERE org_id = $1 AND layer = $2 AND (key = $3 OR key LIKE $4)`+vis+`
		ORDER BY COALESCE(valid_from, created_at)`,
		append([]any{orgID, layer, key, escapeLike(key) + "@%"}, visArgs...)...)
	if err != nil {
		return nil, err
	}
	return scanRecords(rows)
}

// durableLayers are where facts live (working memory is short-lived Q&A).
var durableLayers = []string{string(domain.LayerLongTerm), string(domain.LayerOrganizational)}

func (r *PostgresMemoryRepository) ListValidAt(ctx context.Context, orgID uuid.UUID, t time.Time, limit int) ([]*domain.MemoryRecord, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	vis, visArgs := visibleClause(ctx, 5)
	rows, err := r.db.Query(ctx, `SELECT `+recordColumns+` FROM memory_records
		WHERE org_id = $1 AND layer = ANY($2) AND status NOT IN ('Forgotten', 'Archived')
		  AND COALESCE(valid_from, created_at) <= $3 AND (valid_until IS NULL OR valid_until > $3)`+vis+`
		ORDER BY COALESCE(valid_from, created_at) DESC LIMIT $4`,
		append([]any{orgID, durableLayers, t, clampLimit(limit)}, visArgs...)...)
	if err != nil {
		return nil, err
	}
	return scanRecords(rows)
}

func (r *PostgresMemoryRepository) ListChangedSince(ctx context.Context, orgID uuid.UUID, since time.Time, limit int) ([]*domain.MemoryRecord, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	vis, visArgs := visibleClause(ctx, 5)
	rows, err := r.db.Query(ctx, `SELECT `+recordColumns+` FROM memory_records
		WHERE org_id = $1 AND layer = ANY($2) AND status NOT IN ('Forgotten')
		  AND (COALESCE(valid_from, created_at) >= $3 OR (valid_until IS NOT NULL AND valid_until >= $3))`+vis+`
		ORDER BY GREATEST(COALESCE(valid_from, created_at), COALESCE(valid_until, 'epoch'::timestamptz)) DESC LIMIT $4`,
		append([]any{orgID, durableLayers, since, clampLimit(limit)}, visArgs...)...)
	if err != nil {
		return nil, err
	}
	return scanRecords(rows)
}

func clampLimit(n int) int {
	if n <= 0 || n > 500 {
		return 200
	}
	return n
}

func escapeLike(s string) string {
	out := make([]rune, 0, len(s))
	for _, c := range s {
		if c == '%' || c == '_' || c == '\\' {
			out = append(out, '\\')
		}
		out = append(out, c)
	}
	return string(out)
}
