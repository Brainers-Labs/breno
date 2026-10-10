package agentdefs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"company-brain/api/internal/governance/actionpolicy"
	"company-brain/api/internal/infrastructure/database/postgres"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Repository persists definitions and their versions, always per workspace.
type Repository interface {
	// Create stores a definition with its first version.
	Create(ctx context.Context, d *Definition, v *Version) error
	Get(ctx context.Context, orgID, id uuid.UUID) (*Definition, error)
	List(ctx context.Context, orgID uuid.UUID, includeArchived bool) ([]*Definition, error)
	// AddVersion stores v as the next version and makes it current.
	AddVersion(ctx context.Context, orgID, id uuid.UUID, name, description, avatar, visibility string, v *Version) (*Definition, error)
	SetStatus(ctx context.Context, orgID, id uuid.UUID, status string) error
	GetVersion(ctx context.Context, orgID, id uuid.UUID, version int) (*Version, error)
	ListVersions(ctx context.Context, orgID, id uuid.UUID) ([]*Version, error)
}

// Pool is the subset of pgxpool used here.
type Pool interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Begin(ctx context.Context) (pgx.Tx, error)
}

type PGRepository struct{ pool Pool }

func NewPGRepository(pool Pool) *PGRepository { return &PGRepository{pool: pool} }

const defColumns = `id, org_id, name, description, runtime, owner_id, status, current_version, created_at, updated_at, avatar, visibility`
const verColumns = `id, definition_id, org_id, version, instructions, tool_grants, max_risk, approval_policy, approver_roles, approval_ttl_minutes, created_by, created_at, skill_ids`

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (r *PGRepository) Create(ctx context.Context, d *Definition, v *Version) error {
	ctx = postgres.ScopeToOrg(ctx, d.OrgID)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `INSERT INTO agent_definitions (`+defColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		d.ID, d.OrgID, d.Name, d.Description, d.Runtime, d.OwnerID, d.Status, d.CurrentVersion, d.CreatedAt, d.UpdatedAt, d.Avatar, d.Visibility); err != nil {
		if isUniqueViolation(err) {
			return ErrNameTaken
		}
		return fmt.Errorf("create agent: %w", err)
	}
	if err := insertVersion(ctx, tx, v); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func insertVersion(ctx context.Context, tx pgx.Tx, v *Version) error {
	policy, _ := json.Marshal(v.ApprovalPolicy)
	_, err := tx.Exec(ctx, `INSERT INTO agent_versions (`+verColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		v.ID, v.DefinitionID, v.OrgID, v.Version, v.Instructions, v.ToolGrants, string(v.MaxRisk), policy,
		v.ApproverRoles, v.ApprovalTTLMinutes, v.CreatedBy, v.CreatedAt, nonNilIDs(v.SkillIDs))
	if err != nil {
		return fmt.Errorf("create agent version: %w", err)
	}
	return nil
}

func (r *PGRepository) Get(ctx context.Context, orgID, id uuid.UUID) (*Definition, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	d, err := scanDef(r.pool.QueryRow(ctx, `SELECT `+defColumns+` FROM agent_definitions WHERE org_id=$1 AND id=$2`, orgID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	d.Version, err = r.GetVersion(ctx, orgID, id, d.CurrentVersion)
	return d, err
}

func (r *PGRepository) List(ctx context.Context, orgID uuid.UUID, includeArchived bool) ([]*Definition, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	rows, err := r.pool.Query(ctx, `SELECT `+defColumns+` FROM agent_definitions
		WHERE org_id=$1 AND ($2 OR status <> 'archived') ORDER BY lower(name)`, orgID, includeArchived)
	if err != nil {
		return nil, fmt.Errorf("list agents: %w", err)
	}
	var defs []*Definition
	for rows.Next() {
		d, err := scanDef(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		defs = append(defs, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, d := range defs {
		if d.Version, err = r.GetVersion(ctx, orgID, d.ID, d.CurrentVersion); err != nil {
			return nil, err
		}
	}
	if defs == nil {
		defs = []*Definition{}
	}
	return defs, nil
}

func (r *PGRepository) AddVersion(ctx context.Context, orgID, id uuid.UUID, name, description, avatar, visibility string, v *Version) (*Definition, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var next int
	// Lock the definition so concurrent edits get consecutive versions.
	err = tx.QueryRow(ctx, `UPDATE agent_definitions SET current_version = current_version + 1, name=$3, description=$4, avatar=$5, visibility=$6, updated_at=NOW()
		WHERE org_id=$1 AND id=$2 AND status <> 'archived' RETURNING current_version`, orgID, id, name, description, avatar, visibility).Scan(&next)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrNameTaken
		}
		return nil, err
	}
	v.Version = next
	if err := insertVersion(ctx, tx, v); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.Get(ctx, orgID, id)
}

func (r *PGRepository) SetStatus(ctx context.Context, orgID, id uuid.UUID, status string) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	tag, err := r.pool.Exec(ctx, `UPDATE agent_definitions SET status=$3, updated_at=NOW() WHERE org_id=$1 AND id=$2 AND status <> 'archived'`, orgID, id, status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *PGRepository) GetVersion(ctx context.Context, orgID, id uuid.UUID, version int) (*Version, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	v, err := scanVersion(r.pool.QueryRow(ctx, `SELECT `+verColumns+` FROM agent_versions WHERE org_id=$1 AND definition_id=$2 AND version=$3`, orgID, id, version))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return v, err
}

func (r *PGRepository) ListVersions(ctx context.Context, orgID, id uuid.UUID) ([]*Version, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	rows, err := r.pool.Query(ctx, `SELECT `+verColumns+` FROM agent_versions WHERE org_id=$1 AND definition_id=$2 ORDER BY version DESC`, orgID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Version{}
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

type scanner interface{ Scan(dest ...any) error }

func scanDef(row scanner) (*Definition, error) {
	var d Definition
	if err := row.Scan(&d.ID, &d.OrgID, &d.Name, &d.Description, &d.Runtime, &d.OwnerID, &d.Status, &d.CurrentVersion, &d.CreatedAt, &d.UpdatedAt, &d.Avatar, &d.Visibility); err != nil {
		return nil, err
	}
	return &d, nil
}

func scanVersion(row scanner) (*Version, error) {
	var v Version
	var risk string
	var policy []byte
	if err := row.Scan(&v.ID, &v.DefinitionID, &v.OrgID, &v.Version, &v.Instructions, &v.ToolGrants, &risk, &policy,
		&v.ApproverRoles, &v.ApprovalTTLMinutes, &v.CreatedBy, &v.CreatedAt, &v.SkillIDs); err != nil {
		return nil, err
	}
	v.MaxRisk = actionpolicy.Risk(risk)
	if err := json.Unmarshal(policy, &v.ApprovalPolicy); err != nil {
		return nil, fmt.Errorf("agent version %d: bad approval policy: %w", v.Version, err)
	}
	if v.ToolGrants == nil {
		v.ToolGrants = []string{}
	}
	v.SkillIDs = nonNilIDs(v.SkillIDs)
	return &v, nil
}

func nonNilIDs(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}
