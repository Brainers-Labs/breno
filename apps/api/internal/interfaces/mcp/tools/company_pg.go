package tools

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PGCompanyReader reads the company context from the real workspace tables.
// The caller's role comes from the membership row, not from the session, so a
// token cannot claim a role it does not hold.
type PGCompanyReader struct {
	Pool *pgxpool.Pool
}

// NewPGCompanyReader returns a reader bound to the API pool.
func NewPGCompanyReader(pool *pgxpool.Pool) *PGCompanyReader {
	return &PGCompanyReader{Pool: pool}
}

func (r *PGCompanyReader) Context(ctx context.Context, orgID, userID uuid.UUID) (*CompanyContext, error) {
	if r == nil || r.Pool == nil {
		return nil, errors.New("company context: database is not configured")
	}
	out := &CompanyContext{
		Workspace: WorkspaceSummary{ID: orgID.String()},
	}
	err := r.Pool.QueryRow(ctx, `
		SELECT o.name, COALESCE(m.role, '')
		FROM organizations o
		LEFT JOIN organization_members m
		  ON m.org_id = o.id AND m.user_id = $2 AND m.deleted_at IS NULL
		WHERE o.id = $1 AND o.deleted_at IS NULL`, orgID, userID).Scan(&out.Workspace.Name, &out.Caller.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("company context: workspace not found")
	}
	if err != nil {
		return nil, fmt.Errorf("company context: read workspace: %w", err)
	}
	if userID != uuid.Nil {
		out.Caller.UserID = userID.String()
	}
	err = r.Pool.QueryRow(ctx, `
		SELECT
		  (SELECT COUNT(*) FROM organization_members WHERE org_id = $1 AND deleted_at IS NULL),
		  (SELECT COUNT(*) FROM knowledge_spaces WHERE org_id = $1),
		  (SELECT COUNT(*) FROM knowledge_sources WHERE org_id = $1 AND deleted_at IS NULL)`, orgID).
		Scan(&out.Counts.Members, &out.Counts.Spaces, &out.Counts.Sources)
	if err != nil {
		return nil, fmt.Errorf("company context: read counts: %w", err)
	}
	return out, nil
}
