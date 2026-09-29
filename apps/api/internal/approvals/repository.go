package approvals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"company-brain/api/internal/governance/actionpolicy"
	"company-brain/api/internal/infrastructure/database/postgres"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Repository persists approvals. Every method is scoped to one workspace.
type Repository interface {
	Create(ctx context.Context, a *Approval) error
	Get(ctx context.Context, orgID, id uuid.UUID) (*Approval, error)
	List(ctx context.Context, orgID uuid.UUID, statuses []Status, limit int) ([]*Approval, error)
	// Decide moves a pending, unexpired approval to approved/rejected. It
	// returns ErrNotPending when another decision (or expiry) won the race.
	Decide(ctx context.Context, orgID, id uuid.UUID, status Status, by uuid.UUID, note string, now time.Time) (*Approval, error)
	// Close moves a pending approval to expired/cancelled regardless of time.
	Close(ctx context.Context, orgID, id uuid.UUID, status Status) (*Approval, error)
	// DuePending lists pending approvals whose expiry has passed.
	DuePending(ctx context.Context, orgID uuid.UUID, now time.Time) ([]*Approval, error)
}

// Pool is the subset of pgxpool used here.
type Pool interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PGRepository is the Postgres implementation.
type PGRepository struct{ pool Pool }

func NewPGRepository(pool Pool) *PGRepository { return &PGRepository{pool: pool} }

const columns = `id, org_id, subject_type, subject_id, title, risk, requested_by, requested_by_kind,
	agent_definition_id, agent_version, reason, payload, evidence, approver_roles, requester_may_approve,
	policy_decision, status, expires_at, decided_by, decided_at, decision_note, created_at, updated_at`

func (r *PGRepository) Create(ctx context.Context, a *Approval) error {
	ctx = postgres.ScopeToOrg(ctx, a.OrgID)
	_, err := r.pool.Exec(ctx, `INSERT INTO approvals (`+columns+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23)`,
		a.ID, a.OrgID, a.SubjectType, a.SubjectID, a.Title, string(a.Risk), a.RequestedBy, a.RequestedByKind,
		a.AgentDefinitionID, a.AgentVersion, a.Reason, jsonOr(a.Payload, "{}"), jsonOr(a.Evidence, "[]"),
		a.ApproverRoles, a.RequesterMayApprove, jsonOr(a.PolicyDecision, "{}"), string(a.Status), a.ExpiresAt,
		a.DecidedBy, a.DecidedAt, a.DecisionNote, a.CreatedAt, a.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create approval: %w", err)
	}
	return nil
}

func (r *PGRepository) Get(ctx context.Context, orgID, id uuid.UUID) (*Approval, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	a, err := scanOne(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM approvals WHERE org_id=$1 AND id=$2`, orgID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return a, err
}

func (r *PGRepository) List(ctx context.Context, orgID uuid.UUID, statuses []Status, limit int) ([]*Approval, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	ss := make([]string, len(statuses))
	for i, s := range statuses {
		ss[i] = string(s)
	}
	rows, err := r.pool.Query(ctx, `SELECT `+columns+` FROM approvals
		WHERE org_id=$1 AND (cardinality($2::text[]) = 0 OR status = ANY($2))
		ORDER BY (status = 'pending') DESC, created_at DESC LIMIT $3`, orgID, ss, limit)
	if err != nil {
		return nil, fmt.Errorf("list approvals: %w", err)
	}
	defer rows.Close()
	return scanAll(rows)
}

func (r *PGRepository) Decide(ctx context.Context, orgID, id uuid.UUID, status Status, by uuid.UUID, note string, now time.Time) (*Approval, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	a, err := scanOne(r.pool.QueryRow(ctx, `UPDATE approvals
		SET status=$3, decided_by=$4, decided_at=$5, decision_note=$6, updated_at=$5
		WHERE org_id=$1 AND id=$2 AND status='pending' AND expires_at > $5
		RETURNING `+columns, orgID, id, string(status), by, now, note))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotPending
	}
	return a, err
}

func (r *PGRepository) Close(ctx context.Context, orgID, id uuid.UUID, status Status) (*Approval, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	a, err := scanOne(r.pool.QueryRow(ctx, `UPDATE approvals SET status=$3, updated_at=NOW()
		WHERE org_id=$1 AND id=$2 AND status='pending' RETURNING `+columns, orgID, id, string(status)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotPending
	}
	return a, err
}

func (r *PGRepository) DuePending(ctx context.Context, orgID uuid.UUID, now time.Time) ([]*Approval, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	rows, err := r.pool.Query(ctx, `SELECT `+columns+` FROM approvals
		WHERE org_id=$1 AND status='pending' AND expires_at <= $2 LIMIT 500`, orgID, now)
	if err != nil {
		return nil, fmt.Errorf("list due approvals: %w", err)
	}
	defer rows.Close()
	return scanAll(rows)
}

type scanner interface{ Scan(dest ...any) error }

func scanOne(row scanner) (*Approval, error) {
	var a Approval
	var risk, status string
	var payload, evidence, decision []byte
	if err := row.Scan(&a.ID, &a.OrgID, &a.SubjectType, &a.SubjectID, &a.Title, &risk, &a.RequestedBy, &a.RequestedByKind,
		&a.AgentDefinitionID, &a.AgentVersion, &a.Reason, &payload, &evidence, &a.ApproverRoles, &a.RequesterMayApprove,
		&decision, &status, &a.ExpiresAt, &a.DecidedBy, &a.DecidedAt, &a.DecisionNote, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return nil, err
	}
	a.Risk = actionpolicy.Risk(risk)
	a.Status = Status(status)
	a.Payload, a.Evidence, a.PolicyDecision = payload, evidence, decision
	if a.ApproverRoles == nil {
		a.ApproverRoles = []string{}
	}
	return &a, nil
}

func scanAll(rows pgx.Rows) ([]*Approval, error) {
	out := []*Approval{}
	for rows.Next() {
		a, err := scanOne(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func jsonOr(v json.RawMessage, def string) []byte {
	if len(v) == 0 {
		return []byte(def)
	}
	return v
}
