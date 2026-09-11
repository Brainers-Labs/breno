package actions

import (
	"context"
	"encoding/json"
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
	if a.ID == uuid.Nil {
		a.ID = uuid.New()
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO actions (id, workspace_id, actor_id, connector_key, action_name, payload, status, ladder_level, result, created_at, approved_at, executed_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		a.ID, a.WorkspaceID, a.ActorID, a.ConnectorKey, a.ActionName, a.Payload, string(a.Status), a.LadderLevel, a.Result, a.CreatedAt, a.ApprovedAt, a.ExecutedAt, a.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create action: %w", err)
	}
	return nil
}

func (r *PGRepository) Get(ctx context.Context, id uuid.UUID) (*Action, error) {
	var a Action
	var status string
	var payload, result []byte
	var createdAt, updatedAt time.Time
	var approvedAt, executedAt *time.Time
	err := r.pool.QueryRow(ctx, `
		SELECT id, workspace_id, actor_id, connector_key, action_name, payload, status, ladder_level, result, created_at, approved_at, executed_at, updated_at
		FROM actions WHERE id=$1`, id).
		Scan(&a.ID, &a.WorkspaceID, &a.ActorID, &a.ConnectorKey, &a.ActionName, &payload, &status, &a.LadderLevel, &result, &createdAt, &approvedAt, &executedAt, &updatedAt)
	if err != nil {
		return nil, fmt.Errorf("get action: %w", err)
	}
	a.Status = Status(status)
	a.Payload = json.RawMessage(payload)
	a.Result = json.RawMessage(result)
	a.CreatedAt = createdAt
	a.UpdatedAt = updatedAt
	a.ApprovedAt = approvedAt
	a.ExecutedAt = executedAt
	return &a, nil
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
	rows, err := r.pool.Query(ctx, `
		SELECT id, workspace_id, actor_id, connector_key, action_name, payload, status, ladder_level, result, created_at, approved_at, executed_at, updated_at
		FROM actions WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list actions: %w", err)
	}
	defer rows.Close()
	return scanActions(rows)
}

func (r *PGRepository) ListByActor(ctx context.Context, actorID uuid.UUID) ([]*Action, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, workspace_id, actor_id, connector_key, action_name, payload, status, ladder_level, result, created_at, approved_at, executed_at, updated_at
		FROM actions WHERE actor_id=$1 ORDER BY created_at DESC`, actorID)
	if err != nil {
		return nil, fmt.Errorf("list actions: %w", err)
	}
	defer rows.Close()
	return scanActions(rows)
}

func scanActions(rows pgx.Rows) ([]*Action, error) {
	var out []*Action
	for rows.Next() {
		var a Action
		var status string
		var payload, result []byte
		var createdAt, updatedAt time.Time
		var approvedAt, executedAt *time.Time
		if err := rows.Scan(&a.ID, &a.WorkspaceID, &a.ActorID, &a.ConnectorKey, &a.ActionName, &payload, &status, &a.LadderLevel, &result, &createdAt, &approvedAt, &executedAt, &updatedAt); err != nil {
			return nil, err
		}
		a.Status = Status(status)
		a.Payload = json.RawMessage(payload)
		a.Result = json.RawMessage(result)
		a.CreatedAt = createdAt
		a.UpdatedAt = updatedAt
		a.ApprovedAt = approvedAt
		a.ExecutedAt = executedAt
		out = append(out, &a)
	}
	return out, rows.Err()
}
