package routines

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	agentApp "company-brain/api/internal/agent/application"
	agentdomain "company-brain/api/internal/agent/domain"
	"company-brain/api/internal/agentdefs"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/infrastructure/database/postgres/postgrestest"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Against Postgres (TEST_PG_DSN: a throwaway database with every migration)
// with a controllable clock and fake agent runtime.

type fakeAgents struct {
	mu        sync.Mutex
	defs      map[uuid.UUID]*agentdefs.Definition
	launchErr error
	launches  []launch
	tasks     map[uuid.UUID]*agentdomain.Task
	order     []uuid.UUID
}

type launch struct {
	org, user uuid.UUID
	role      string
	goal      string
}

func (f *fakeAgents) Get(_ context.Context, org, id uuid.UUID) (*agentdefs.Definition, error) {
	if d, ok := f.defs[id]; ok && d.OrgID == org {
		return d, nil
	}
	return nil, agentdefs.ErrNotFound
}

func (f *fakeAgents) Launch(_ context.Context, org, user uuid.UUID, role string, id uuid.UUID, goal string, _ json.RawMessage) (*agentdomain.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.launchErr != nil {
		return nil, f.launchErr
	}
	f.launches = append(f.launches, launch{org, user, role, goal})
	t := &agentdomain.Task{ID: uuid.New(), OrgID: org, Status: agentdomain.StatusRunning}
	f.tasks[t.ID] = t
	f.order = append(f.order, t.ID)
	return t, nil
}

func (f *fakeAgents) GetTask(_ context.Context, org, id uuid.UUID) (*agentdomain.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if t, ok := f.tasks[id]; ok && t.OrgID == org {
		return t, nil
	}
	return nil, errors.New("no task")
}

func (f *fakeAgents) finish(i int, status agentdomain.TaskStatus, outputs, errMsg string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t := f.tasks[f.order[i]]
	t.Status, t.Outputs, t.ErrorMsg = status, json.RawMessage(outputs), errMsg
}

type roleMap map[uuid.UUID]string

func (r roleMap) MemberRole(_ context.Context, user, _ uuid.UUID) (string, error) {
	return r[user], nil
}

type notes struct {
	mu   sync.Mutex
	sent []string
}

func (n *notes) Notify(_ context.Context, _, _ uuid.UUID, title, msg string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.sent = append(n.sent, title+" | "+msg)
	return nil
}

func (n *notes) last() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	if len(n.sent) == 0 {
		return ""
	}
	return n.sent[len(n.sent)-1]
}

type env struct {
	svc          *Service
	agents       *fakeAgents
	notes        *notes
	roles        roleMap
	org, other   uuid.UUID
	owner, admin uuid.UUID
	member       uuid.UUID
	agent        uuid.UUID
	clock        time.Time
	pool         *pgxpool.Pool
}

// ctx is the context the tests act under: the workspace's own.
//
// It is not decoration. Every scheduling table (routines, routine_runs,
// agent_definitions) is under FORCE row-level security, and the policy reads
// the workspace from the connection the pool hands out — which it takes from
// the context. In production the org arrives from the authenticated request or
// from the scheduler ticking for one workspace; a test that passed a bare
// context would insert nothing, read nothing, and pass against an empty
// database while looking like it had proved something.
func (e *env) ctx() context.Context {
	return postgres.WithOrgID(context.Background(), e.org)
}

func setup(t *testing.T) *env {
	pool := postgrestest.Pool(t)
	e := &env{org: uuid.New(), other: uuid.New(), owner: uuid.New(), admin: uuid.New(), member: uuid.New(), agent: uuid.New(), pool: pool}
	ctx := e.ctx()
	exec := func(q string, args ...any) {
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations (id, name) VALUES ($1, 'Routines A'), ($2, 'Routines B')`, e.org, e.other)
	for _, u := range []uuid.UUID{e.owner, e.admin, e.member} {
		exec(`INSERT INTO users (id, email, name, password_hash, status) VALUES ($1, $2, 'U', 'x', 'active')`, u, u.String()+"@example.com")
	}
	exec(`INSERT INTO agent_definitions (id, org_id, name, runtime) VALUES ($1, $2, 'Weekly reporter', 'Custom')`, e.agent, e.org)
	e.agents = &fakeAgents{defs: map[uuid.UUID]*agentdefs.Definition{
		e.agent: {ID: e.agent, OrgID: e.org, Name: "Weekly reporter", Status: agentdefs.StatusActive},
	}, tasks: map[uuid.UUID]*agentdomain.Task{}}
	e.notes = &notes{}
	e.roles = roleMap{e.owner: "member", e.admin: "admin", e.member: "member"}
	e.clock = time.Date(2026, 9, 28, 8, 0, 0, 0, time.UTC) // Monday
	e.svc = NewService(NewRepository(pool), e.agents, e.agents, e.roles, e.notes, nil, nil)
	e.svc.now = func() time.Time { return e.clock }
	return e
}

func (e *env) actor(u uuid.UUID) Actor { return Actor{OrgID: e.org, UserID: u, Role: e.roles[u]} }

func (e *env) input() Input {
	return Input{Name: "Monday report", AgentDefinitionID: e.agent, Instructions: "Summarize last week's decisions.",
		Schedule: Schedule{Kind: KindWeekly, Days: []int{1}, Times: []string{"09:00"}, Timezone: "UTC"}}
}

func (e *env) runs(t *testing.T, id uuid.UUID) []*Run {
	runs, err := e.svc.Runs(e.ctx(), e.org, id)
	if err != nil {
		t.Fatal(err)
	}
	return runs
}

func TestRoutineRunsOnScheduleExactlyOnce(t *testing.T) {
	e := setup(t)
	ctx := e.ctx()
	r, err := e.svc.Create(ctx, e.actor(e.owner), e.input())
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 9, 28, 9, 0, 0, 0, time.UTC); !r.NextRunAt.Equal(want) || r.AgentName != "Weekly reporter" {
		t.Fatalf("next %v agent %q", r.NextRunAt, r.AgentName)
	}

	e.clock = e.clock.Add(30 * time.Minute) // 08:30: not due
	e.svc.Tick(ctx, e.org)
	if len(e.agents.launches) != 0 {
		t.Fatal("ran early")
	}

	e.clock = time.Date(2026, 9, 28, 9, 0, 20, 0, time.UTC)
	e.svc.Tick(ctx, e.org)
	if len(e.agents.launches) != 1 {
		t.Fatalf("launches %d", len(e.agents.launches))
	}
	l := e.agents.launches[0]
	if l.user != e.owner || l.role != "member" || !strings.Contains(l.goal, "Summarize last week's decisions.") || !strings.Contains(l.goal, "Mon 28 Sep 2026 09:00") {
		t.Fatalf("launch %+v", l)
	}
	got, _ := e.svc.Get(ctx, e.org, r.ID)
	if want := time.Date(2026, 10, 5, 9, 0, 0, 0, time.UTC); !got.NextRunAt.Equal(want) {
		t.Fatalf("advanced to %v", got.NextRunAt)
	}

	// A second replica (or a restart) that still sees the old slot can't
	// fire it again: the slot's run already exists.
	if _, err := e.pool.Exec(ctx, `UPDATE routines SET next_run_at = '2026-09-28T09:00:00Z' WHERE id = $1`, r.ID); err != nil {
		t.Fatal(err)
	}
	e.svc.Tick(ctx, e.org)
	if len(e.agents.launches) != 1 {
		t.Fatal("a slot must run exactly once")
	}

	// The agent finishes with one proposal waiting for approval: the run
	// records it and the owner is told (destination notify).
	e.agents.finish(0, agentdomain.StatusSucceeded, `{"result":"3 decisions last week.","action_outcomes":[{"tool":"slack:slack_post","status":"waiting_for_approval"}]}`, "")
	e.svc.Tick(ctx, e.org)
	runs := e.runs(t, r.ID)
	if len(runs) != 1 || runs[0].Status != RunSucceeded || runs[0].Summary != "3 decisions last week." || !strings.Contains(string(runs[0].ActionOutcomes), "waiting_for_approval") {
		t.Fatalf("run %+v", runs[0])
	}
	if n := e.notes.last(); !strings.Contains(n, "Routine: Monday report") || !strings.Contains(n, "1 proposed action is waiting for approval") {
		t.Fatalf("notification %q", n)
	}
}

func TestRoutineFailuresAreReported(t *testing.T) {
	e := setup(t)
	ctx := e.ctx()
	in := e.input()
	in.Destination = DestHistory
	r, _ := e.svc.Create(ctx, e.actor(e.owner), in)

	e.clock = time.Date(2026, 9, 28, 9, 1, 0, 0, time.UTC)
	e.svc.Tick(ctx, e.org)
	e.agents.finish(0, agentdomain.StatusFailed, `{}`, "model unavailable")
	e.svc.Tick(ctx, e.org)
	if runs := e.runs(t, r.ID); runs[0].Status != RunFailed || runs[0].Error != "model unavailable" {
		t.Fatalf("run %+v", runs[0])
	}
	if n := e.notes.last(); !strings.Contains(n, "Routine failed: Monday report") {
		t.Fatalf("failures always notify, even with history destination: %q", n)
	}

	// The agent was paused: the routine pauses instead of failing every week.
	e.agents.launchErr = agentdefs.ErrNotActive
	e.clock = time.Date(2026, 10, 5, 9, 1, 0, 0, time.UTC)
	e.svc.Tick(ctx, e.org)
	got, _ := e.svc.Get(ctx, e.org, r.ID)
	if got.Status != StatusPaused || !strings.Contains(got.PauseReason, "paused or archived") {
		t.Fatalf("routine %+v", got)
	}
}

func TestMissedSlotIsSkippedNotRunLate(t *testing.T) {
	e := setup(t)
	ctx := e.ctx()
	r, _ := e.svc.Create(ctx, e.actor(e.owner), e.input())
	e.clock = time.Date(2026, 9, 28, 11, 0, 0, 0, time.UTC) // two hours late
	e.svc.Tick(ctx, e.org)
	if len(e.agents.launches) != 0 {
		t.Fatal("a slot missed by more than the grace period must not run late")
	}
	runs := e.runs(t, r.ID)
	if len(runs) != 1 || runs[0].Status != RunSkipped || !strings.Contains(runs[0].Error, "missed") {
		t.Fatalf("runs %+v", runs)
	}
	got, _ := e.svc.Get(ctx, e.org, r.ID)
	if want := time.Date(2026, 10, 5, 9, 0, 0, 0, time.UTC); !got.NextRunAt.Equal(want) {
		t.Fatalf("next %v", got.NextRunAt)
	}
}

func TestOwnerWhoLeftPausesRoutine(t *testing.T) {
	e := setup(t)
	ctx := e.ctx()
	r, _ := e.svc.Create(ctx, e.actor(e.owner), e.input())
	delete(e.roles, e.owner)
	e.clock = time.Date(2026, 9, 28, 9, 0, 30, 0, time.UTC)
	e.svc.Tick(ctx, e.org)
	got, _ := e.svc.Get(ctx, e.org, r.ID)
	if len(e.agents.launches) != 0 || got.Status != StatusPaused {
		t.Fatalf("launches %d status %s", len(e.agents.launches), got.Status)
	}
}

func TestPermissionsAndIsolation(t *testing.T) {
	e := setup(t)
	ctx := e.ctx()
	viewer := Actor{OrgID: e.org, UserID: uuid.New(), Role: "viewer"}
	if _, err := e.svc.Create(ctx, viewer, e.input()); !errors.Is(err, ErrForbidden) {
		t.Fatalf("viewer: %v", err)
	}
	bad := e.input()
	bad.Schedule = Schedule{Kind: KindCron, Cron: "* * * * *"}
	if _, err := e.svc.Create(ctx, e.actor(e.owner), bad); !errors.Is(err, ErrInvalid) {
		t.Fatalf("every minute: %v", err)
	}
	other := e.input()
	other.AgentDefinitionID = uuid.New()
	if _, err := e.svc.Create(ctx, e.actor(e.owner), other); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown agent: %v", err)
	}

	r, _ := e.svc.Create(ctx, e.actor(e.owner), e.input())
	if _, err := e.svc.SetPaused(ctx, e.actor(e.member), r.ID, true); !errors.Is(err, ErrForbidden) {
		t.Fatalf("another member: %v", err)
	}
	if _, err := e.svc.SetPaused(ctx, e.actor(e.admin), r.ID, true); err != nil {
		t.Fatalf("admin: %v", err)
	}
	if _, err := e.svc.Get(ctx, e.other, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other workspace: %v", err)
	}

	// Run now works while paused and leaves the schedule alone.
	run, err := e.svc.RunNow(ctx, e.actor(e.owner), r.ID)
	if err != nil || run.Trigger != TriggerManual || len(e.agents.launches) != 1 {
		t.Fatalf("run now %+v %v", run, err)
	}
	// Resuming schedules from now, not the missed slots.
	e.clock = time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)
	got, _ := e.svc.SetPaused(ctx, e.actor(e.owner), r.ID, false)
	if want := time.Date(2026, 10, 12, 9, 0, 0, 0, time.UTC); got.Status != StatusActive || !got.NextRunAt.Equal(want) {
		t.Fatalf("resumed %+v", got)
	}
	if err := e.svc.Delete(ctx, e.actor(e.member), r.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("member delete: %v", err)
	}
	if err := e.svc.Delete(ctx, e.actor(e.owner), r.ID); err != nil {
		t.Fatal(err)
	}
}

func TestStuckRunTimesOut(t *testing.T) {
	e := setup(t)
	ctx := e.ctx()
	r, _ := e.svc.Create(ctx, e.actor(e.owner), e.input())
	e.clock = time.Date(2026, 9, 28, 9, 0, 5, 0, time.UTC)
	e.svc.Tick(ctx, e.org)
	e.clock = e.clock.Add(RunTimeout - time.Minute)
	e.svc.Tick(ctx, e.org)
	if runs := e.runs(t, r.ID); runs[0].Status != RunRunning {
		t.Fatalf("still within the timeout: %+v", runs[0])
	}
	e.clock = e.clock.Add(2 * time.Minute)
	e.svc.Tick(ctx, e.org)
	if runs := e.runs(t, r.ID); runs[0].Status != RunFailed || !strings.Contains(runs[0].Error, "didn't finish") {
		t.Fatalf("stuck run: %+v", runs[0])
	}
	if !strings.Contains(e.notes.last(), "Routine failed") {
		t.Fatal("a timed-out run must notify")
	}
}

// ─── Workflow-template targets (the digest trigger) ──────────────────────────

type submit struct {
	org, template, runID uuid.UUID
	instructions         string
}

type wfState struct {
	status  string
	settled bool
}

type fakeWorkflows struct {
	mu        sync.Mutex
	pool      *pgxpool.Pool
	templates map[uuid.UUID]string
	states    map[uuid.UUID]wfState
	submits   []submit
	submitErr error
	nextRun   uuid.UUID
}

func (f *fakeWorkflows) TemplateInfo(_ context.Context, _, id uuid.UUID) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	name, ok := f.templates[id]
	if !ok {
		return "", agentApp.ErrTemplateNotFound
	}
	return name, nil
}

func (f *fakeWorkflows) SubmitTemplate(ctx context.Context, org, templateID uuid.UUID, initialCtx map[string]interface{}, _ map[string]interface{}) (*agentdomain.WorkflowRun, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.submitErr != nil {
		return nil, f.submitErr
	}
	if _, ok := f.templates[templateID]; !ok {
		return nil, agentApp.ErrTemplateNotFound
	}
	f.nextRun = uuid.New()
	instructions := ""
	if initialCtx != nil {
		if v, ok := initialCtx["routine_instructions"].(string); ok {
			instructions = v
		}
	}
	f.submits = append(f.submits, submit{org, templateID, f.nextRun, instructions})
	versionID := uuid.New()
	if f.pool != nil {
		if _, err := f.pool.Exec(ctx,
			`INSERT INTO workflow_versions (id, workflow_template_id, version_number, definition, status)
			 VALUES ($1, $2, $3, '{}', 'Active')`, versionID, templateID, len(f.submits)); err != nil {
			return nil, err
		}
		if _, err := f.pool.Exec(ctx,
			`INSERT INTO workflow_runs (id, org_id, workflow_version_id, status)
			 VALUES ($1, $2, $3, 'Running')`, f.nextRun, org, versionID); err != nil {
			return nil, err
		}
	}
	stored := &agentdomain.WorkflowRun{ID: f.nextRun, OrgID: org, WorkflowVersionID: versionID, Status: agentdomain.RunRunning}
	f.states[f.nextRun] = wfState{status: "Running", settled: false}
	_ = stored
	return stored, nil
}

func (f *fakeWorkflows) TemplateRunState(_ context.Context, _, id uuid.UUID) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	st, ok := f.states[id]
	if !ok {
		return "", false, errors.New("no run")
	}
	return st.status, st.settled, nil
}

func (f *fakeWorkflows) setSettled(id uuid.UUID, status string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.states[id] = wfState{status: status, settled: true}
}

func (e *env) withWorkflows() *fakeWorkflows {
	w := &fakeWorkflows{pool: e.pool, templates: map[uuid.UUID]string{}, states: map[uuid.UUID]wfState{}}
	e.svc.SetWorkflows(w)
	return w
}

// createWorkflowTemplate inserts the row the routines.workflow_template_id
// foreign key requires. The service's fake workflow engine only needs the
// active-template lookup, but the database still enforces the reference.
func (e *env) createWorkflowTemplate(t *testing.T, id uuid.UUID) {
	t.Helper()
	if _, err := e.pool.Exec(e.ctx(),
		`INSERT INTO workflow_templates (id, org_id, name, trigger_event) VALUES ($1, $2, 'weekly-org-digest', 'manual')`,
		id, e.org); err != nil {
		t.Fatal(err)
	}
}

func (e *env) workflowInput(id uuid.UUID) Input {
	in := Input{Name: "Weekly digest", WorkflowTemplateID: &id, Instructions: "Make the weekly digest.",
		Schedule: Schedule{Kind: KindWeekly, Days: []int{1}, Times: []string{"09:00"}, Timezone: "UTC"}}
	return in
}

func TestRoutineWorkflowTargetValidation(t *testing.T) {
	e := setup(t)
	w := e.withWorkflows()
	ctx := e.ctx()
	tpl := uuid.New()
	e.createWorkflowTemplate(t, tpl)
	w.templates[tpl] = "weekly-org-digest"

	// Exactly one target.
	in := e.input()
	in.WorkflowTemplateID = &tpl
	if _, err := e.svc.Create(ctx, e.actor(e.owner), in); !errors.Is(err, ErrInvalid) {
		t.Fatalf("both targets accepted: %v", err)
	}
	neither := e.workflowInput(tpl)
	neither.WorkflowTemplateID = nil
	if _, err := e.svc.Create(ctx, e.actor(e.owner), neither); !errors.Is(err, ErrInvalid) {
		t.Fatalf("no target accepted: %v", err)
	}
	unknown := e.workflowInput(uuid.New())
	if _, err := e.svc.Create(ctx, e.actor(e.owner), unknown); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown template accepted: %v", err)
	}

	// A valid template creates a routine whose target is the template.
	r, err := e.svc.Create(ctx, e.actor(e.owner), e.workflowInput(tpl))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := e.svc.Get(ctx, e.org, r.ID)
	if got.TargetKind != TargetWorkflow || got.WorkflowName != "weekly-org-digest" || got.AgentName != "" {
		t.Fatalf("workflow routine: %+v", got)
	}

	// A routine without workflows wired refuses workflow targets honestly.
	e.svc.SetWorkflows(nil)
	if _, err := e.svc.Create(ctx, e.actor(e.owner), e.workflowInput(tpl)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("created without the engine: %v", err)
	}
}

func TestRoutineWorkflowFiresAndSettles(t *testing.T) {
	e := setup(t)
	w := e.withWorkflows()
	ctx := e.ctx()
	tpl := uuid.New()
	e.createWorkflowTemplate(t, tpl)
	w.templates[tpl] = "weekly-org-digest"
	r, err := e.svc.Create(ctx, e.actor(e.owner), e.workflowInput(tpl))
	if err != nil {
		t.Fatal(err)
	}

	// The scheduled fire submits a run carrying the routine's instructions,
	// and links it on the routine's run row.
	e.clock = e.clock.Add(time.Hour)
	e.svc.Tick(ctx, e.org)
	if len(w.submits) != 1 || w.submits[0].template != tpl || !strings.Contains(w.submits[0].instructions, "weekly digest") {
		t.Fatalf("submits %+v", w.submits)
	}
	runs := e.runs(t, r.ID)
	if len(runs) != 1 || runs[0].Status != RunRunning || runs[0].WorkflowRunID == nil || *runs[0].WorkflowRunID != w.submits[0].runID {
		t.Fatalf("linked run %+v", runs[0])
	}

	// Suspended at its approval gate: still running, no timeout is applied.
	e.clock = e.clock.Add(25 * time.Hour)
	e.svc.Tick(ctx, e.org)
	if runs := e.runs(t, r.ID); runs[0].Status != RunRunning {
		t.Fatalf("suspended gate closed the run: %+v", runs[0])
	}

	// The workflow fails: the routine's run fails and the owner is told.
	w.setSettled(*runs[0].WorkflowRunID, "Failed")
	e.svc.Tick(ctx, e.org)
	if runs := e.runs(t, r.ID); runs[0].Status != RunFailed || !strings.Contains(runs[0].Error, "workflow run failed") {
		t.Fatalf("failed settle %+v", runs[0])
	}
	if !strings.Contains(e.notes.last(), "Routine failed") {
		t.Fatal("failure must notify")
	}

	// A second fire later (next slot) succeeds: the routine run settles with
	// what the scheduler actually knows.
	e.clock = time.Date(2026, 10, 5, 9, 0, 30, 0, time.UTC) // next weekly slot
	e.svc.Tick(ctx, e.org)
	if len(w.submits) != 2 {
		t.Fatalf("submits %d", len(w.submits))
	}
	w.setSettled(w.submits[1].runID, "Succeeded")
	e.svc.Tick(ctx, e.org)
	runs = e.runs(t, r.ID)
	if runs[0].Status != RunSucceeded || runs[0].Summary != "the workflow run succeeded" {
		t.Fatalf("succeeded settle %+v", runs[0])
	}
}

func TestRoutineWorkflowMissingTemplatePauses(t *testing.T) {
	e := setup(t)
	w := e.withWorkflows()
	ctx := e.ctx()
	tpl := uuid.New()
	e.createWorkflowTemplate(t, tpl)
	w.templates[tpl] = "weekly-org-digest"
	r, err := e.svc.Create(ctx, e.actor(e.owner), e.workflowInput(tpl))
	if err != nil {
		t.Fatal(err)
	}
	// The template loses its published version: a permanent problem pauses
	// the routine instead of failing every night.
	w.submitErr = agentApp.ErrTemplateNotActive
	e.clock = e.clock.Add(time.Hour)
	e.svc.Tick(ctx, e.org)
	got, _ := e.svc.Get(ctx, e.org, r.ID)
	if got.Status != StatusPaused || !strings.Contains(got.PauseReason, "published version") {
		t.Fatalf("paused: %+v", got)
	}
	runs := e.runs(t, r.ID)
	if len(runs) != 1 || runs[0].Status != RunFailed {
		t.Fatalf("run %+v", runs[0])
	}
}
