package routines

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Routine is a scheduled instruction for a governed agent, or a scheduled
// firing of a workflow template (the digest trigger).
type Routine struct {
	ID                 uuid.UUID  `json:"id"`
	OrgID              uuid.UUID  `json:"-"`
	OwnerID            uuid.UUID  `json:"owner_id"`
	Name               string     `json:"name"`
	AgentDefinitionID  uuid.UUID  `json:"agent_definition_id"`
	AgentName          string     `json:"agent_name"`
	WorkflowTemplateID *uuid.UUID `json:"workflow_template_id,omitempty"`
	WorkflowName       string     `json:"workflow_name,omitempty"`
	// TargetKind: how this routine fires — an agent definition or a
	// workflow template. Derived at scan time from which id is set.
	TargetKind   string     `json:"target_kind"`
	Instructions string     `json:"instructions"`
	Schedule                // flattened: schedule_kind, days, times, cron, timezone
	Destination  string     `json:"destination"`
	RunOnce      bool       `json:"run_once"`
	Status       string     `json:"status"`
	PauseReason  string     `json:"pause_reason,omitempty"`
	NextRunAt    *time.Time `json:"next_run_at,omitempty"`
	LastRunAt    *time.Time `json:"last_run_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	LastRun      *Run       `json:"last_run,omitempty"`
}

// Run is one execution of a routine.
type Run struct {
	ID             uuid.UUID       `json:"id"`
	RoutineID      uuid.UUID       `json:"routine_id"`
	Trigger        string          `json:"trigger"`
	ScheduledFor   time.Time       `json:"scheduled_for"`
	Status         string          `json:"status"`
	TaskID         *uuid.UUID      `json:"task_id,omitempty"`
	WorkflowRunID  *uuid.UUID      `json:"workflow_run_id,omitempty"`
	Summary        string          `json:"summary"`
	ActionOutcomes json.RawMessage `json:"action_outcomes"`
	Error          string          `json:"error,omitempty"`
	StartedAt      *time.Time      `json:"started_at,omitempty"`
	FinishedAt     *time.Time      `json:"finished_at,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
}

// Statuses.
const (
	StatusActive = "active"
	StatusPaused = "paused"

	RunQueued    = "queued"
	RunRunning   = "running"
	RunSucceeded = "succeeded"
	RunFailed    = "failed"
	RunSkipped   = "skipped"

	TriggerSchedule = "schedule"
	TriggerManual   = "manual"

	DestNotify  = "notify"
	DestHistory = "history"

	// What a routine fires: an agent definition, or a workflow template.
	TargetAgent    = "agent"
	TargetWorkflow = "workflow"
)

// ErrNotFound: no such routine in the workspace.
var ErrNotFound = errors.New("routine not found")

// Pool is the subset of pgxpool used here.
type Pool interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Repository stores routines and runs (tenant-isolated by RLS).
type Repository struct{ pool Pool }

func NewRepository(pool Pool) *Repository { return &Repository{pool: pool} }

const routineCols = `r.id, r.org_id, r.owner_id, r.name, r.agent_definition_id, COALESCE(a.name, ''),
	r.workflow_template_id, COALESCE(wt.name, ''), r.instructions,
	r.schedule_kind, r.days, r.times, r.cron, r.timezone, r.destination, r.status, r.pause_reason,
	r.next_run_at, r.last_run_at, r.created_at, r.updated_at, r.run_once`

const routineFrom = ` FROM routines r
	LEFT JOIN agent_definitions a ON a.id = r.agent_definition_id
	LEFT JOIN workflow_templates wt ON wt.id = r.workflow_template_id`

// targetOf derives the routine's target kind from which id column is set
// (the 109 constraint guarantees exactly one).
func targetOf(wfTemplate *uuid.UUID) string {
	if wfTemplate != nil {
		return TargetWorkflow
	}
	return TargetAgent
}

func scanRoutine(row interface{ Scan(...any) error }) (*Routine, error) {
	var r Routine
	var days []int16
	var agentDef uuid.NullUUID
	var wfTemplate *uuid.UUID
	err := row.Scan(&r.ID, &r.OrgID, &r.OwnerID, &r.Name, &agentDef, &r.AgentName,
		&wfTemplate, &r.WorkflowName, &r.Instructions,
		&r.Kind, &days, &r.Times, &r.Cron, &r.Timezone, &r.Destination, &r.Status, &r.PauseReason,
		&r.NextRunAt, &r.LastRunAt, &r.CreatedAt, &r.UpdatedAt, &r.RunOnce)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if agentDef.Valid {
		r.AgentDefinitionID = agentDef.UUID
	}
	r.WorkflowTemplateID = wfTemplate
	r.TargetKind = targetOf(wfTemplate)
	if r.Times == nil {
		r.Times = []string{}
	}
	r.Days = make([]int, len(days))
	for i, d := range days {
		r.Days[i] = int(d)
	}
	if r.Times == nil {
		r.Times = []string{}
	}
	return &r, err
}

func days16(days []int) []int16 {
	out := make([]int16, len(days))
	for i, d := range days {
		out[i] = int16(d) // #nosec G115 -- conversion is bounded by the surrounding range/format
	}
	return out
}

func (r *Repository) Create(ctx context.Context, x *Routine) error {
	ctx = postgres.ScopeToOrg(ctx, x.OrgID)
	return r.pool.QueryRow(ctx, `INSERT INTO routines (org_id, owner_id, name, agent_definition_id, workflow_template_id, instructions,
		schedule_kind, days, times, cron, timezone, destination, status, next_run_at, run_once)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING id, created_at, updated_at`,
		x.OrgID, x.OwnerID, x.Name, agentNull(x.AgentDefinitionID, x.TargetKind), x.WorkflowTemplateID, x.Instructions,
		x.Kind, days16(x.Days), nonNil(x.Times), x.Cron,
		x.Timezone, x.Destination, x.Status, x.NextRunAt, x.RunOnce).Scan(&x.ID, &x.CreatedAt, &x.UpdatedAt)
}

// agentNull keeps the agent column NULL unless the routine targets an
// agent — the 109 constraint allows exactly one target to be set.
func agentNull(agentID uuid.UUID, target string) uuid.NullUUID {
	if target == TargetAgent && agentID != uuid.Nil {
		return uuid.NullUUID{UUID: agentID, Valid: true}
	}
	return uuid.NullUUID{}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func (r *Repository) Update(ctx context.Context, x *Routine) error {
	ctx = postgres.ScopeToOrg(ctx, x.OrgID)
	tag, err := r.pool.Exec(ctx, `UPDATE routines SET name = $3, agent_definition_id = $4, workflow_template_id = $5,
		instructions = $6, schedule_kind = $7, days = $8, times = $9, cron = $10, timezone = $11, destination = $12,
		status = $13, pause_reason = $14, next_run_at = $15, run_once = $16, updated_at = NOW()
		WHERE org_id = $1 AND id = $2`,
		x.OrgID, x.ID, x.Name, agentNull(x.AgentDefinitionID, x.TargetKind), x.WorkflowTemplateID,
		x.Instructions, x.Kind, days16(x.Days), nonNil(x.Times), x.Cron,
		x.Timezone, x.Destination, x.Status, x.PauseReason, x.NextRunAt, x.RunOnce)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (r *Repository) Get(ctx context.Context, orgID, id uuid.UUID) (*Routine, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	return scanRoutine(r.pool.QueryRow(ctx, `SELECT `+routineCols+routineFrom+` WHERE r.org_id = $1 AND r.id = $2`, orgID, id))
}

func (r *Repository) List(ctx context.Context, orgID uuid.UUID) ([]*Routine, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	return r.list(ctx, `SELECT `+routineCols+routineFrom+` WHERE r.org_id = $1 ORDER BY r.created_at`, orgID)
}

// Due returns active routines whose next run is at or before now.
func (r *Repository) Due(ctx context.Context, orgID uuid.UUID, now time.Time) ([]*Routine, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	return r.list(ctx, `SELECT `+routineCols+routineFrom+`
		WHERE r.org_id = $1 AND r.status = 'active' AND r.next_run_at <= $2 ORDER BY r.next_run_at LIMIT 100`, orgID, now)
}

func (r *Repository) list(ctx context.Context, q string, args ...any) ([]*Routine, error) {
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Routine{}
	for rows.Next() {
		x, err := scanRoutine(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (r *Repository) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	tag, err := r.pool.Exec(ctx, `DELETE FROM routines WHERE org_id = $1 AND id = $2`, orgID, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// Advance moves the next run forward, only if it is still at the slot the
// caller saw (so two schedulers can't skip a slot between them).
func (r *Repository) Advance(ctx context.Context, orgID, id uuid.UUID, from time.Time, next *time.Time) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	_, err := r.pool.Exec(ctx, `UPDATE routines SET next_run_at = $4, last_run_at = $3, updated_at = NOW()
		WHERE org_id = $1 AND id = $2 AND next_run_at = $3`, orgID, id, from, next)
	return err
}

// Pause stops a routine with a reason people can read.
func (r *Repository) Pause(ctx context.Context, orgID, id uuid.UUID, reason string) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	_, err := r.pool.Exec(ctx, `UPDATE routines SET status = 'paused', pause_reason = $3, updated_at = NOW()
		WHERE org_id = $1 AND id = $2`, orgID, id, reason)
	return err
}

// ClaimRun records a run for a slot. For scheduled slots it reports false
// when the slot was already claimed (by another replica, or before a
// restart) — the exactly-once guarantee.
//
// now comes from the scheduler's clock, like every timestamp the timeouts
// compare against, so app and database clock skew can't cause them.
func (r *Repository) ClaimRun(ctx context.Context, orgID, routineID uuid.UUID, trigger string, slot, now time.Time, status, errMsg string) (*Run, bool, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	var run Run
	err := r.pool.QueryRow(ctx, `INSERT INTO routine_runs (org_id, routine_id, trigger, scheduled_for, status, error, created_at, finished_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7, CASE WHEN $5 = 'skipped' THEN $7::timestamptz END) ON CONFLICT DO NOTHING
		RETURNING id, routine_id, trigger, scheduled_for, status, created_at`,
		orgID, routineID, trigger, slot, status, errMsg, now).Scan(&run.ID, &run.RoutineID, &run.Trigger, &run.ScheduledFor, &run.Status, &run.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &run, true, nil
}

// Started marks a run as running with its agent task.
func (r *Repository) Started(ctx context.Context, orgID, runID, taskID uuid.UUID, now time.Time) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	_, err := r.pool.Exec(ctx, `UPDATE routine_runs SET status = 'running', task_id = $3, started_at = $4
		WHERE org_id = $1 AND id = $2`, orgID, runID, taskID, now)
	return err
}

// StartedWorkflow links a run to the workflow run it fired. There is no
// agent task; the workflow run — and its HumanApproval gate — is the
// progress, and settle() watches it.
func (r *Repository) StartedWorkflow(ctx context.Context, orgID, runID, workflowRunID uuid.UUID, now time.Time) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	_, err := r.pool.Exec(ctx, `UPDATE routine_runs SET status = 'running', workflow_run_id = $3, started_at = $4
		WHERE org_id = $1 AND id = $2`, orgID, runID, workflowRunID, now)
	return err
}

// Finish records a run's outcome.
func (r *Repository) Finish(ctx context.Context, orgID, runID uuid.UUID, status, summary, errMsg string, outcomes json.RawMessage, now time.Time) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	if len(outcomes) == 0 || string(outcomes) == "null" {
		outcomes = json.RawMessage(`[]`)
	}
	_, err := r.pool.Exec(ctx, `UPDATE routine_runs SET status = $3, summary = $4, error = $5, action_outcomes = $6, finished_at = $7
		WHERE org_id = $1 AND id = $2 AND status IN ('queued', 'running')`, orgID, runID, status, summary, errMsg, outcomes, now)
	return err
}

const runCols = `id, routine_id, trigger, scheduled_for, status, task_id, workflow_run_id, summary, action_outcomes, error, started_at, finished_at, created_at`

func scanRun(row interface{ Scan(...any) error }) (*Run, error) {
	var x Run
	err := row.Scan(&x.ID, &x.RoutineID, &x.Trigger, &x.ScheduledFor, &x.Status, &x.TaskID, &x.WorkflowRunID,
		&x.Summary, &x.ActionOutcomes, &x.Error, &x.StartedAt, &x.FinishedAt, &x.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &x, err
}

// Runs returns a routine's history, newest first.
func (r *Repository) Runs(ctx context.Context, orgID, routineID uuid.UUID, limit int) ([]*Run, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	rows, err := r.pool.Query(ctx, `SELECT `+runCols+` FROM routine_runs WHERE org_id = $1 AND routine_id = $2
		ORDER BY created_at DESC LIMIT $3`, orgID, routineID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Run{}
	for rows.Next() {
		x, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// OpenRuns returns queued and running runs in the workspace.
func (r *Repository) OpenRuns(ctx context.Context, orgID uuid.UUID) ([]*Run, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	rows, err := r.pool.Query(ctx, `SELECT `+runCols+` FROM routine_runs WHERE org_id = $1 AND status IN ('queued', 'running')
		ORDER BY created_at LIMIT 200`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Run{}
	for rows.Next() {
		x, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
