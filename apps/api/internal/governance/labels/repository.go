package labels

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository hides pgx behind an interface so tests inject a mock.
type Repository interface {
	CreateLabel(ctx context.Context, l *Label) error
	GetLabel(ctx context.Context, id uuid.UUID) (*Label, error)
	GetLabelBySensitivity(ctx context.Context, workspaceID uuid.UUID, sensitivity string) (*Label, error)
	ListLabels(ctx context.Context, workspaceID uuid.UUID) ([]*Label, error)
	DeleteLabel(ctx context.Context, workspaceID, id uuid.UUID) error
	GrantLabel(ctx context.Context, g *Grant) error
	RevokeGrant(ctx context.Context, workspaceID, grantID uuid.UUID) error
	ListGrants(ctx context.Context, workspaceID uuid.UUID) ([]*Grant, error)
	ListGrantsForActor(ctx context.Context, workspaceID, userID uuid.UUID, roleIDs []uuid.UUID) ([]*Grant, error)
	AllowedSensitivities(ctx context.Context, workspaceID, userID uuid.UUID, roleIDs []uuid.UUID) (map[string]struct{}, error)
}

type Pool interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type PGRepository struct {
	pool Pool
}

func NewPGRepository(pool *pgxpool.Pool) *PGRepository {
	return &PGRepository{pool: pool}
}

func NewRepositoryWithPool(pool Pool) *PGRepository { return &PGRepository{pool: pool} }

func (r *PGRepository) CreateLabel(ctx context.Context, l *Label) error {
	if l.ID == uuid.Nil {
		l.ID = uuid.New()
	}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO knowledge_labels (id, workspace_id, name, sensitivity, description, created_by)
		VALUES ($1,$2,$3,$4,$5,$6)
		RETURNING created_at`, l.ID, l.WorkspaceID, l.Name, l.Sensitivity, l.Description, l.CreatedBy).Scan(&l.CreatedAt)
	if err != nil {
		return fmt.Errorf("create label: %w", err)
	}
	return nil
}

func (r *PGRepository) GetLabel(ctx context.Context, id uuid.UUID) (*Label, error) {
	var l Label
	err := r.pool.QueryRow(ctx, `
		SELECT id, workspace_id, name, sensitivity, description, created_by, created_at
		FROM knowledge_labels WHERE id=$1`, id).
		Scan(&l.ID, &l.WorkspaceID, &l.Name, &l.Sensitivity, &l.Description, &l.CreatedBy, &l.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("get label: %w", err)
	}
	return &l, nil
}

func (r *PGRepository) GetLabelBySensitivity(ctx context.Context, workspaceID uuid.UUID, sensitivity string) (*Label, error) {
	var l Label
	err := r.pool.QueryRow(ctx, `
		SELECT id, workspace_id, name, sensitivity, description, created_by, created_at
		FROM knowledge_labels WHERE workspace_id=$1 AND sensitivity=$2`, workspaceID, sensitivity).
		Scan(&l.ID, &l.WorkspaceID, &l.Name, &l.Sensitivity, &l.Description, &l.CreatedBy, &l.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("get label by sensitivity: %w", err)
	}
	return &l, nil
}

func (r *PGRepository) ListLabels(ctx context.Context, workspaceID uuid.UUID) ([]*Label, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, workspace_id, name, sensitivity, description, created_by, created_at
		FROM knowledge_labels WHERE workspace_id=$1 ORDER BY sensitivity`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list labels: %w", err)
	}
	defer rows.Close()
	var out []*Label
	for rows.Next() {
		var l Label
		if err := rows.Scan(&l.ID, &l.WorkspaceID, &l.Name, &l.Sensitivity, &l.Description, &l.CreatedBy, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &l)
	}
	return out, rows.Err()
}

func (r *PGRepository) DeleteLabel(ctx context.Context, workspaceID, id uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM knowledge_labels WHERE id=$1 AND workspace_id=$2`, id, workspaceID)
	if err != nil {
		return fmt.Errorf("delete label: %w", err)
	}
	return nil
}

func (r *PGRepository) GrantLabel(ctx context.Context, g *Grant) error {
	if g.ID == uuid.Nil {
		g.ID = uuid.New()
	}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO label_grants (id, workspace_id, label_id, role_id, user_id, granted_by)
		VALUES ($1,$2,$3,$4,$5,$6)
		RETURNING created_at`, g.ID, g.WorkspaceID, g.LabelID, g.RoleID, g.UserID, g.GrantedBy).Scan(&g.CreatedAt)
	if err != nil {
		return fmt.Errorf("grant label: %w", err)
	}
	return nil
}

func (r *PGRepository) RevokeGrant(ctx context.Context, workspaceID, grantID uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM label_grants WHERE id=$1 AND workspace_id=$2`, grantID, workspaceID)
	if err != nil {
		return fmt.Errorf("revoke grant: %w", err)
	}
	return nil
}

func (r *PGRepository) ListGrants(ctx context.Context, workspaceID uuid.UUID) ([]*Grant, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, workspace_id, label_id, role_id, user_id, granted_by, created_at
		FROM label_grants WHERE workspace_id=$1`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list grants: %w", err)
	}
	defer rows.Close()
	var out []*Grant
	for rows.Next() {
		var g Grant
		if err := rows.Scan(&g.ID, &g.WorkspaceID, &g.LabelID, &g.RoleID, &g.UserID, &g.GrantedBy, &g.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &g)
	}
	return out, rows.Err()
}

func (r *PGRepository) ListGrantsForActor(ctx context.Context, workspaceID, userID uuid.UUID, roleIDs []uuid.UUID) ([]*Grant, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT g.id, g.workspace_id, g.label_id, g.role_id, g.user_id, g.granted_by, g.created_at
		FROM label_grants g
		JOIN knowledge_labels l ON l.id = g.label_id
		WHERE g.workspace_id=$1
		  AND (g.user_id=$2 OR g.role_id = ANY($3))
	`, workspaceID, userID, roleIDs)
	if err != nil {
		return nil, fmt.Errorf("list grants for actor: %w", err)
	}
	defer rows.Close()
	var out []*Grant
	for rows.Next() {
		var g Grant
		if err := rows.Scan(&g.ID, &g.WorkspaceID, &g.LabelID, &g.RoleID, &g.UserID, &g.GrantedBy, &g.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &g)
	}
	return out, rows.Err()
}

func (r *PGRepository) AllowedSensitivities(ctx context.Context, workspaceID, userID uuid.UUID, roleIDs []uuid.UUID) (map[string]struct{}, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT l.sensitivity
		FROM label_grants g
		JOIN knowledge_labels l ON l.id = g.label_id
		WHERE g.workspace_id=$1
		  AND (g.user_id=$2 OR g.role_id = ANY($3))
	`, workspaceID, userID, roleIDs)
	if err != nil {
		return nil, fmt.Errorf("allowed sensitivities: %w", err)
	}
	defer rows.Close()
	out := map[string]struct{}{SensitivityPublic: {}, SensitivityInternal: {}}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out[s] = struct{}{}
	}
	return out, rows.Err()
}
