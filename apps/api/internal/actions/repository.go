package actions

import (
	"company-brain/api/internal/infrastructure/database/postgres"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository hides pgx behind an interface for mockability.
type Repository interface {
	Create(ctx context.Context, a *Action) error
	Get(ctx context.Context, id uuid.UUID) (*Action, error)
	// GetInOrg returns the action only if it belongs to the workspace.
	GetInOrg(ctx context.Context, orgID, id uuid.UUID) (*Action, error)
	SetApproval(ctx context.Context, orgID, id, approvalID uuid.UUID) error
	UpdateStatus(ctx context.Context, id uuid.UUID, status Status, result json.RawMessage) error
	ListByWorkspace(ctx context.Context, workspaceID uuid.UUID) ([]*Action, error)
	ListByActor(ctx context.Context, actorID uuid.UUID) ([]*Action, error)
}

type Pool interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PGRepository is the Postgres implementation.
type PGRepository struct {
	pool Pool
}

func NewPGRepository(pool *pgxpool.Pool) *PGRepository {
	return &PGRepository{pool: pool}
}

func NewRepositoryWithPool(pool Pool) *PGRepository { return &PGRepository{pool: pool} }

func (r *PGRepository) Create(ctx context.Context, a *Action) error {
	ctx = postgres.ScopeToOrg(ctx, a.WorkspaceID)
	if a.ID == uuid.Nil {
		a.ID = uuid.New()
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO actions (`+actionColumns+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)`,
		a.ID, a.WorkspaceID, a.ActorID, a.ConnectorKey, a.ActionName, a.Payload, string(a.Status), a.LadderLevel, a.Result, a.CreatedAt, a.ApprovedAt, a.ExecutedAt, a.UpdatedAt,
		nullIfEmpty(a.Risk), kindOrUser(a.RequestedByKind), a.AgentDefinitionID, a.AgentVersion, a.ApprovalID, a.Reason)
	if err != nil {
		return fmt.Errorf("create action: %w", err)
	}
	return nil
}

func (r *PGRepository) Get(ctx context.Context, id uuid.UUID) (*Action, error) {
	a, err := scanAction(r.pool.QueryRow(ctx, `SELECT `+actionColumns+` FROM actions WHERE id=$1`, id))
	if err != nil {
		return nil, fmt.Errorf("get action: %w", err)
	}
	return a, nil
}

func (r *PGRepository) GetInOrg(ctx context.Context, orgID, id uuid.UUID) (*Action, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	a, err := scanAction(r.pool.QueryRow(ctx, `SELECT `+actionColumns+` FROM actions WHERE workspace_id=$1 AND id=$2`, orgID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrActionNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get action: %w", err)
	}
	return a, nil
}

func (r *PGRepository) SetApproval(ctx context.Context, orgID, id, approvalID uuid.UUID) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	_, err := r.pool.Exec(ctx, `UPDATE actions SET approval_id=$3, updated_at=NOW() WHERE workspace_id=$1 AND id=$2`, orgID, id, approvalID)
	if err != nil {
		return fmt.Errorf("link approval: %w", err)
	}
	return nil
}

func (r *PGRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status Status, result json.RawMessage) error {
	now := time.Now()
	var err error
	if status == StatusApproved {
		_, err = r.pool.Exec(ctx, `UPDATE actions SET status=$2, approved_at=$3, updated_at=$4 WHERE id=$1`, id, string(status), now, now)
	} else if status == StatusExecuted {
		_, err = r.pool.Exec(ctx, `UPDATE actions SET status=$2, result=$3, executed_at=$4, updated_at=$4 WHERE id=$1`, id, string(status), result, now)
	} else {
		_, err = r.pool.Exec(ctx, `UPDATE actions SET status=$2, updated_at=$3 WHERE id=$1`, id, string(status), now)
	}
	if err != nil {
		return fmt.Errorf("update action status: %w", err)
	}
	return nil
}

func (r *PGRepository) ListByWorkspace(ctx context.Context, workspaceID uuid.UUID) ([]*Action, error) {
	ctx = postgres.ScopeToOrg(ctx, workspaceID)
	rows, err := r.pool.Query(ctx, `
		SELECT `+actionColumns+`
		FROM actions WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list actions: %w", err)
	}
	defer rows.Close()
	return scanActions(rows)
}

func (r *PGRepository) ListByActor(ctx context.Context, actorID uuid.UUID) ([]*Action, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+actionColumns+`
		FROM actions WHERE actor_id=$1 ORDER BY created_at DESC`, actorID)
	if err != nil {
		return nil, fmt.Errorf("list actions: %w", err)
	}
	defer rows.Close()
	return scanActions(rows)
}

const actionColumns = `id, workspace_id, actor_id, connector_key, action_name, payload, status, ladder_level, result,
	created_at, approved_at, executed_at, updated_at, risk, requested_by_kind, agent_definition_id, agent_version, approval_id, reason`

type rowScanner interface{ Scan(dest ...any) error }

func scanAction(row rowScanner) (*Action, error) {
	var a Action
	var status string
	var payload, result []byte
	var risk *string
	if err := row.Scan(&a.ID, &a.WorkspaceID, &a.ActorID, &a.ConnectorKey, &a.ActionName, &payload, &status, &a.LadderLevel, &result,
		&a.CreatedAt, &a.ApprovedAt, &a.ExecutedAt, &a.UpdatedAt, &risk, &a.RequestedByKind, &a.AgentDefinitionID, &a.AgentVersion, &a.ApprovalID, &a.Reason); err != nil {
		return nil, err
	}
	a.Status = Status(status)
	a.Payload = json.RawMessage(payload)
	a.Result = json.RawMessage(result)
	if risk != nil {
		a.Risk = *risk
	}
	return &a, nil
}

func scanActions(rows pgx.Rows) ([]*Action, error) {
	var out []*Action
	for rows.Next() {
		a, err := scanAction(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func kindOrUser(k string) string {
	if k == "" {
		return "user"
	}
	return k
}
