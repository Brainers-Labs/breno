package contextbridge

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository hides pgx behind an interface so tests inject a fake Pool.
type Repository interface {
	Create(ctx context.Context, b *BridgeRequest) error
	Get(ctx context.Context, id uuid.UUID) (*BridgeRequest, error)
	ListByActor(ctx context.Context, actorID uuid.UUID) ([]*BridgeRequest, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status Status, consentedAt *time.Time) error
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

func (r *PGRepository) Create(ctx context.Context, b *BridgeRequest) error {
	if b.ID == uuid.Nil {
		b.ID = uuid.New()
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO bridge_requests (id, source_workspace_id, target_workspace_id, actor_id, reason, status, created_at, consented_at, expires_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		b.ID, b.SourceWorkspaceID, b.TargetWorkspaceID, b.ActorID, b.Reason, string(b.Status), b.CreatedAt, b.ConsentedAt, b.ExpiresAt, b.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create bridge: %w", err)
	}
	return nil
}

func (r *PGRepository) Get(ctx context.Context, id uuid.UUID) (*BridgeRequest, error) {
	var b BridgeRequest
	var status string
	err := r.pool.QueryRow(ctx, `
		SELECT id, source_workspace_id, target_workspace_id, actor_id, reason, status, created_at, consented_at, expires_at, updated_at
		FROM bridge_requests WHERE id=$1`, id).
		Scan(&b.ID, &b.SourceWorkspaceID, &b.TargetWorkspaceID, &b.ActorID, &b.Reason, &status, &b.CreatedAt, &b.ConsentedAt, &b.ExpiresAt, &b.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("get bridge: %w", err)
	}
	b.Status = Status(status)
	return &b, nil
}

func (r *PGRepository) ListByActor(ctx context.Context, actorID uuid.UUID) ([]*BridgeRequest, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, source_workspace_id, target_workspace_id, actor_id, reason, status, created_at, consented_at, expires_at, updated_at
		FROM bridge_requests WHERE actor_id=$1 ORDER BY created_at DESC`, actorID)
	if err != nil {
		return nil, fmt.Errorf("list bridges: %w", err)
	}
	defer rows.Close()
	var out []*BridgeRequest
	for rows.Next() {
		var b BridgeRequest
		var status string
		if err := rows.Scan(&b.ID, &b.SourceWorkspaceID, &b.TargetWorkspaceID, &b.ActorID, &b.Reason, &status, &b.CreatedAt, &b.ConsentedAt, &b.ExpiresAt, &b.UpdatedAt); err != nil {
			return nil, err
		}
		b.Status = Status(status)
		out = append(out, &b)
	}
	return out, rows.Err()
}

func (r *PGRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status Status, consentedAt *time.Time) error {
	if consentedAt != nil {
		_, err := r.pool.Exec(ctx, `UPDATE bridge_requests SET status=$2, consented_at=$3, updated_at=NOW() WHERE id=$1`, id, string(status), *consentedAt)
		if err != nil {
			return fmt.Errorf("update bridge status: %w", err)
		}
		return nil
	}
	_, err := r.pool.Exec(ctx, `UPDATE bridge_requests SET status=$2, updated_at=NOW() WHERE id=$1`, id, string(status))
	if err != nil {
		return fmt.Errorf("update bridge status: %w", err)
	}
	return nil
}
