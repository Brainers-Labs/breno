package skills

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Pool is the subset of pgxpool used here.
type Pool interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Repository stores skills and versions (tenant-isolated by RLS).
type Repository struct{ pool Pool }

func NewRepository(pool Pool) *Repository { return &Repository{pool: pool} }

const skillCols = `id, org_id, name, owner_id, status, approved_version, latest_version, created_at, updated_at, category, description, library_key`

func scanSkill(row interface{ Scan(...any) error }) (*Skill, error) {
	var s Skill
	err := row.Scan(&s.ID, &s.OrgID, &s.Name, &s.OwnerID, &s.Status, &s.ApprovedVersion, &s.LatestVersion, &s.CreatedAt, &s.UpdatedAt, &s.Category, &s.Description, &s.LibraryKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	s.Candidates = []*Version{}
	return &s, err
}

const versionCols = `id, skill_id, version, state, purpose, trigger, required_context, required_tools, steps,
	decision_rules, exceptions, approval_points, expected_output, evidence_requirements, success_metrics,
	source, source_ref, based_on_version, created_by, created_at, reviewed_by, reviewed_at, review_note, last_validated_at, body_md`

func scanVersion(row interface{ Scan(...any) error }) (*Version, error) {
	var v Version
	var steps, ref []byte
	err := row.Scan(&v.ID, &v.SkillID, &v.Version, &v.State, &v.Purpose, &v.Trigger, &v.RequiredContext, &v.RequiredTools, &steps,
		&v.DecisionRules, &v.Exceptions, &v.ApprovalPoints, &v.ExpectedOutput, &v.EvidenceRequirements, &v.SuccessMetrics,
		&v.Source, &ref, &v.BasedOn, &v.CreatedBy, &v.CreatedAt, &v.ReviewedBy, &v.ReviewedAt, &v.ReviewNote, &v.LastValidated, &v.BodyMD)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(steps, &v.Steps)
	_ = json.Unmarshal(ref, &v.SourceRef)
	return &v, nil
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func insertVersion(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, v *Version) error {
	steps, _ := json.Marshal(v.Steps)
	ref, _ := json.Marshal(v.SourceRef)
	if v.SourceRef == nil {
		ref = []byte(`{}`)
	}
	return tx.QueryRow(ctx, `INSERT INTO skill_versions (skill_id, org_id, version, state, purpose, trigger, required_context,
		required_tools, steps, decision_rules, exceptions, approval_points, expected_output, evidence_requirements,
		success_metrics, source, source_ref, based_on_version, created_by, reviewed_by, reviewed_at, review_note, last_validated_at, body_md)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24)
		RETURNING id, created_at`,
		v.SkillID, orgID, v.Version, v.State, v.Purpose, v.Trigger, v.RequiredContext, v.RequiredTools, steps,
		v.DecisionRules, v.Exceptions, v.ApprovalPoints, v.ExpectedOutput, v.EvidenceRequirements, v.SuccessMetrics,
		v.Source, ref, v.BasedOn, v.CreatedBy, v.ReviewedBy, v.ReviewedAt, v.ReviewNote, v.LastValidated, v.BodyMD).Scan(&v.ID, &v.CreatedAt)
}

// CreateWithDraft creates a skill and its first (candidate) version.
// SkillMeta is a skill's library listing: category, description, and the
// library entry it came from.
type SkillMeta struct {
	Category, Description, LibraryKey string
}

func (r *Repository) CreateWithDraft(ctx context.Context, orgID uuid.UUID, name string, owner uuid.UUID, meta SkillMeta, v *Version) (*Skill, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	s, err := scanSkill(tx.QueryRow(ctx, `INSERT INTO skills (org_id, name, owner_id, latest_version, category, description, library_key) VALUES ($1,$2,$3,1,$4,$5,$6)
		RETURNING `+skillCols, orgID, name, owner, meta.Category, meta.Description, meta.LibraryKey))
	if isUnique(err) {
		return nil, ErrNameTaken
	}
	if err != nil {
		return nil, err
	}
	v.SkillID, v.Version = s.ID, 1
	if err := insertVersion(ctx, tx, orgID, v); err != nil {
		return nil, err
	}
	return s, tx.Commit(ctx)
}

// AddVersion adds the next version (a draft, or an approved restore).
func (r *Repository) AddVersion(ctx context.Context, orgID, skillID uuid.UUID, v *Version) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var next int
	if err := tx.QueryRow(ctx, `UPDATE skills SET latest_version = latest_version + 1, updated_at = NOW()
		WHERE org_id = $1 AND id = $2 AND status = 'active' RETURNING latest_version`, orgID, skillID).Scan(&next); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	v.SkillID, v.Version = skillID, next
	if v.State == StateApproved {
		if err := supersede(ctx, tx, orgID, skillID); err != nil {
			return err
		}
	}
	if err := insertVersion(ctx, tx, orgID, v); err != nil {
		return err
	}
	if v.State == StateApproved {
		if _, err := tx.Exec(ctx, `UPDATE skills SET approved_version = $3 WHERE org_id = $1 AND id = $2`, orgID, skillID, next); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func supersede(ctx context.Context, tx pgx.Tx, orgID, skillID uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE skill_versions SET state = 'superseded' WHERE org_id = $1 AND skill_id = $2 AND state = 'approved'`, orgID, skillID)
	return err
}

// Review approves or rejects a candidate. Approving supersedes the previous
// approved version and points the skill at this one, atomically.
func (r *Repository) Review(ctx context.Context, orgID, skillID uuid.UUID, version int, approve bool, by uuid.UUID, note string, at time.Time) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var state string
	if err := tx.QueryRow(ctx, `SELECT state FROM skill_versions WHERE org_id = $1 AND skill_id = $2 AND version = $3 FOR UPDATE`,
		orgID, skillID, version).Scan(&state); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if state != StateCandidate {
		return ErrNotCandidate
	}
	newState := StateRejected
	if approve {
		newState = StateApproved
		if err := supersede(ctx, tx, orgID, skillID); err != nil {
			return err
		}
	}
	var validated any
	if approve {
		validated = at
	}
	if _, err := tx.Exec(ctx, `UPDATE skill_versions SET state = $4, reviewed_by = $5, reviewed_at = $6, review_note = $7, last_validated_at = $8
		WHERE org_id = $1 AND skill_id = $2 AND version = $3`, orgID, skillID, version, newState, by, at, note, validated); err != nil {
		return err
	}
	if approve {
		if _, err := tx.Exec(ctx, `UPDATE skills SET approved_version = $3, updated_at = NOW() WHERE org_id = $1 AND id = $2`, orgID, skillID, version); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// MarkValidated records that the approved version was confirmed still right.
func (r *Repository) MarkValidated(ctx context.Context, orgID, skillID uuid.UUID, at time.Time) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	tag, err := r.pool.Exec(ctx, `UPDATE skill_versions SET last_validated_at = $3 WHERE org_id = $1 AND skill_id = $2 AND state = 'approved'`, orgID, skillID, at)
	if err == nil && tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: the skill has no approved version", ErrInvalid)
	}
	return err
}

func (r *Repository) SetStatus(ctx context.Context, orgID, skillID uuid.UUID, status string) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	tag, err := r.pool.Exec(ctx, `UPDATE skills SET status = $3, updated_at = NOW() WHERE org_id = $1 AND id = $2`, orgID, skillID, status)
	if isUnique(err) {
		return ErrNameTaken
	}
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (r *Repository) Get(ctx context.Context, orgID, id uuid.UUID) (*Skill, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	s, err := scanSkill(r.pool.QueryRow(ctx, `SELECT `+skillCols+` FROM skills WHERE org_id = $1 AND id = $2`, orgID, id))
	if err != nil {
		return nil, err
	}
	return s, r.fill(ctx, orgID, []*Skill{s})
}

func (r *Repository) List(ctx context.Context, orgID uuid.UUID, includeArchived bool) ([]*Skill, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	rows, err := r.pool.Query(ctx, `SELECT `+skillCols+` FROM skills WHERE org_id = $1 AND ($2 OR status = 'active') ORDER BY lower(name)`, orgID, includeArchived)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Skill{}
	for rows.Next() {
		s, err := scanSkill(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return out, r.fill(ctx, orgID, out)
}

// fill loads each skill's approved version and open candidates.
func (r *Repository) fill(ctx context.Context, orgID uuid.UUID, skills []*Skill) error {
	if len(skills) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(skills))
	byID := map[uuid.UUID]*Skill{}
	for i, s := range skills {
		ids[i], byID[s.ID] = s.ID, s
	}
	rows, err := r.pool.Query(ctx, `SELECT `+versionCols+` FROM skill_versions
		WHERE org_id = $1 AND skill_id = ANY($2) AND state IN ('approved', 'candidate') ORDER BY version`, orgID, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return err
		}
		s := byID[v.SkillID]
		if v.State == StateApproved {
			s.Approved = v
		} else {
			s.Candidates = append(s.Candidates, v)
		}
	}
	return rows.Err()
}

func (r *Repository) Versions(ctx context.Context, orgID, skillID uuid.UUID) ([]*Version, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	rows, err := r.pool.Query(ctx, `SELECT `+versionCols+` FROM skill_versions WHERE org_id = $1 AND skill_id = $2 ORDER BY version DESC`, orgID, skillID)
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

func (r *Repository) Version(ctx context.Context, orgID, skillID uuid.UUID, version int) (*Version, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	return scanVersion(r.pool.QueryRow(ctx, `SELECT `+versionCols+` FROM skill_versions WHERE org_id = $1 AND skill_id = $2 AND version = $3`, orgID, skillID, version))
}
