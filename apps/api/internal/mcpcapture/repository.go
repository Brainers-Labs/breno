package mcpcapture

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// PGRepository stores capture drafts in Postgres. Every query carries its own
// org predicate (RLS underneath is only the safety net — 023).
type PGRepository struct {
	db Querier
}

// Querier is the pgx pool surface the repository uses.
type Querier interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func NewPGRepository(db Querier) *PGRepository { return &PGRepository{db: db} }

const columns = `id, org_id, user_id, title, content, visibility, status, client_hint,
	approval_id, document_id, expires_at, created_at, updated_at`

type row struct {
	approvalID *uuid.UUID
	documentID *uuid.UUID
}

func scanOne(r pgx.Row) (*Draft, error) {
	var d Draft
	var x row
	err := r.Scan(&d.ID, &d.OrgID, &d.UserID, &d.Title, &d.Content, &d.Visibility,
		&d.Status, &d.ClientHint, &x.approvalID, &x.documentID,
		&d.ExpiresAt, &d.CreatedAt, &d.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrDraftNotFound
	}
	if err != nil {
		return nil, err
	}
	d.ApprovalID, d.DocumentID = x.approvalID, x.documentID
	return &d, nil
}

func (r *PGRepository) Create(ctx context.Context, d *Draft) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO mcp_capture_drafts
			(id, org_id, user_id, title, content, visibility, status, client_hint, approval_id, document_id, expires_at, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		d.ID, d.OrgID, d.UserID, d.Title, d.Content, d.Visibility, d.Status, d.ClientHint,
		nilOrNil(d.ApprovalID), nilOrNil(d.DocumentID), d.ExpiresAt, d.CreatedAt, d.UpdatedAt)
	return err
}

func (r *PGRepository) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`DELETE FROM mcp_capture_drafts WHERE org_id = $1 AND id = $2`, orgID, id)
	return err
}

func (r *PGRepository) SetApproval(ctx context.Context, orgID, draftID, approvalID uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE mcp_capture_drafts SET approval_id = $3, updated_at = now()
		 WHERE org_id = $1 AND id = $2`, orgID, draftID, approvalID)
	return err
}

// SetRecorded marks the draft executed: confirmed, with the item it produced.
// Both confirm paths (MCP claim and web decision) converge here.
func (r *PGRepository) SetDocument(ctx context.Context, orgID, draftID uuid.UUID, docID *uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE mcp_capture_drafts SET document_id = $3, status = $4, updated_at = now()
		 WHERE org_id = $1 AND id = $2`, orgID, draftID, nilOrNil(docID), StatusConfirmed)
	return err
}

func (r *PGRepository) SetStatus(ctx context.Context, orgID, id uuid.UUID, status string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE mcp_capture_drafts SET status = $3, updated_at = now()
		 WHERE org_id = $1 AND id = $2 AND status = $4`,
		orgID, id, status, StatusProposed)
	return err
}

// Release rolls a claim back to proposed — only when the claim really died
// before execution (no document yet). Once a document exists, the confirm has
// happened and cannot be invisibly undone.
func (r *PGRepository) Release(ctx context.Context, orgID, id uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE mcp_capture_drafts SET status = $3, updated_at = now()
		 WHERE org_id = $1 AND id = $2 AND status = $4 AND document_id IS NULL`,
		orgID, id, StatusProposed, StatusConfirmed)
	return err
}

// Claim flips proposed→confirmed atomically. When the update matches nothing,
// Get on the caller's side classifies why: not found, wrong status, expired.
func (r *PGRepository) Claim(ctx context.Context, orgID, id uuid.UUID, now time.Time) (*Draft, error) {
	rw, err := scanOne(r.db.QueryRow(ctx,
		`UPDATE mcp_capture_drafts SET status = $3, updated_at = $4
		 WHERE org_id = $1 AND id = $2 AND status = $5 AND expires_at > $4
		 RETURNING `+columns,
		orgID, id, StatusConfirmed, now, StatusProposed))
	if err != nil {
		if errors.Is(err, ErrDraftNotFound) {
			return nil, fmt.Errorf("%w: no proposed draft claimed", ErrDraftNotProposed)
		}
		return nil, err
	}
	return rw, nil
}

func (r *PGRepository) Get(ctx context.Context, orgID, id uuid.UUID) (*Draft, error) {
	return scanOne(r.db.QueryRow(ctx,
		`SELECT `+columns+` FROM mcp_capture_drafts WHERE org_id = $1 AND id = $2`, orgID, id))
}

func nilOrNil(p *uuid.UUID) any {
	if p == nil {
		return nil
	}
	return *p
}
