package routines

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	agentApp "company-brain/api/internal/agent/application"
	agentdomain "company-brain/api/internal/agent/domain"
	agentdefs "company-brain/api/internal/agentdefs"
	"company-brain/api/internal/governance/actionpolicy"

	"github.com/google/uuid"
)

// Timing rules.
const (
	// MissedGrace: a slot found later than this (the scheduler wasn't
	// running) is recorded as skipped instead of running late.
	MissedGrace = 30 * time.Minute
	// StartTimeout: a claimed run that never got an agent task.
	StartTimeout = 5 * time.Minute
	// RunTimeout: an agent task that never finished.
	RunTimeout = 30 * time.Minute
)

// Errors.
var (
	ErrForbidden = errors.New("only the routine's owner or a workspace owner or admin can change it")
	ErrInvalid   = errors.New("invalid routine")
)

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Store is the repository as the service uses it.
type Store interface {
	Create(ctx context.Context, x *Routine) error
	Update(ctx context.Context, x *Routine) error
	Get(ctx context.Context, orgID, id uuid.UUID) (*Routine, error)
	List(ctx context.Context, orgID uuid.UUID) ([]*Routine, error)
	Due(ctx context.Context, orgID uuid.UUID, now time.Time) ([]*Routine, error)
	Delete(ctx context.Context, orgID, id uuid.UUID) error
	Advance(ctx context.Context, orgID, id uuid.UUID, from time.Time, next *time.Time) error
	Pause(ctx context.Context, orgID, id uuid.UUID, reason string) error
	ClaimRun(ctx context.Context, orgID, routineID uuid.UUID, trigger string, slot, now time.Time, status, errMsg string) (*Run, bool, error)
	Started(ctx context.Context, orgID, runID, taskID uuid.UUID, now time.Time) error
	StartedWorkflow(ctx context.Context, orgID, runID, workflowRunID uuid.UUID, now time.Time) error
	Finish(ctx context.Context, orgID, runID uuid.UUID, status, summary, errMsg string, outcomes json.RawMessage, now time.Time) error
	Runs(ctx context.Context, orgID, routineID uuid.UUID, limit int) ([]*Run, error)
	OpenRuns(ctx context.Context, orgID uuid.UUID) ([]*Run, error)
}

// Workflows is how a routine fires a workflow template (the digest
// trigger): submit a run of the template's current published version, read
// a run's settlement, and describe a template for validation.
//
// SubmitTemplate resolves the Active version server-side; nothing about a
// scheduled submission weakens the definition — a HumanApproval node in
// the template files its gate exactly as for a manual run.
type Workflows interface {
	TemplateInfo(ctx context.Context, orgID, templateID uuid.UUID) (name string, err error)
	SubmitTemplate(ctx context.Context, orgID, templateID uuid.UUID, initialCtx map[string]interface{}, trigger map[string]interface{}) (*agentdomain.WorkflowRun, error)
	TemplateRunState(ctx context.Context, orgID, runID uuid.UUID) (status string, settled bool, err error)
}

// Agents is the governed-agent service (agentdefs.Service).
type Agents interface {
	Get(ctx context.Context, orgID, id uuid.UUID) (*agentdefs.Definition, error)
	Launch(ctx context.Context, orgID, userID uuid.UUID, role string, id uuid.UUID, goal string, inputs json.RawMessage) (*agentdomain.Task, error)
}

// Tasks reads agent task state (the orchestrator).
type Tasks interface {
	GetTask(ctx context.Context, orgID, id uuid.UUID) (*agentdomain.Task, error)
}

// Roles resolves a person's current role in a workspace ("" if not a member).
type Roles interface {
	MemberRole(ctx context.Context, userID, workspaceID uuid.UUID) (string, error)
}

// Notifier delivers an in-app notification.
type Notifier interface {
	Notify(ctx context.Context, orgID, userID uuid.UUID, title, message string) error
}

// Auditor records routine changes.
type Auditor interface {
	Write(ctx context.Context, orgID, userID uuid.UUID, act, resourceID string, details map[string]any) error
}

// Service manages routines and runs them.
type Service struct {
	store     Store
	agents    Agents
	tasks     Tasks
	workflows Workflows
	roles     Roles
	notify    Notifier
	audit     Auditor
	now       func() time.Time
	log       *slog.Logger
}

func NewService(store Store, agents Agents, tasks Tasks, roles Roles, notify Notifier, audit Auditor, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{store: store, agents: agents, tasks: tasks, roles: roles, notify: notify, audit: audit, now: time.Now, log: log}
}

// SetWorkflows wires the workflow engine so routines may target workflow
// templates. Routines that only launch agents work without it.
func (s *Service) SetWorkflows(w Workflows) { s.workflows = w }

// Actor is who is asking.
type Actor struct {
	OrgID, UserID uuid.UUID
	Role          string
}

func (a Actor) isAdmin() bool {
	return actionpolicy.IsManager(a.Role)
}

func (a Actor) canChange(r *Routine) bool { return a.isAdmin() || r.OwnerID == a.UserID }

// Input creates or updates a routine.
type Input struct {
	Name              string    `json:"name"`
	AgentDefinitionID uuid.UUID `json:"agent_definition_id"`
	// WorkflowTemplateID targets a workflow template instead of an agent
	// (e.g. the seeded weekly-org-digest). Exactly one of the two is set.
	WorkflowTemplateID *uuid.UUID `json:"workflow_template_id,omitempty"`
	Instructions       string     `json:"instructions"`
	Schedule
	Destination string `json:"destination"`
	Paused      bool   `json:"paused"`
	// RunOnce: run at the next slot only, then pause.
	RunOnce bool `json:"run_once"`
}

// validate checks the input and returns the compiled schedule.
func (s *Service) validate(ctx context.Context, orgID uuid.UUID, in *Input) (*compiled, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 120 {
		return nil, invalid("name must be 1–120 characters")
	}
	in.Instructions = strings.TrimSpace(in.Instructions)
	if in.Instructions == "" || len(in.Instructions) > 3500 {
		return nil, invalid("instructions must be 1–3,500 characters")
	}
	switch in.Destination {
	case "":
		in.Destination = DestNotify
	case DestNotify, DestHistory:
	default:
		return nil, invalid("destination must be notify or history")
	}
	if in.Timezone == "" {
		in.Timezone = "UTC"
	}
	c, err := in.Schedule.Compile()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	hasAgent := in.AgentDefinitionID != uuid.Nil
	hasWorkflow := in.WorkflowTemplateID != nil && *in.WorkflowTemplateID != uuid.Nil
	if hasAgent == hasWorkflow {
		return nil, invalid("choose exactly one target: an agent or a workflow template")
	}
	if hasAgent {
		d, err := s.agents.Get(ctx, orgID, in.AgentDefinitionID)
		if err != nil {
			return nil, invalid("choose one of this workspace's agents")
		}
		if d.Status != agentdefs.StatusActive {
			return nil, invalid("%s is %s; resume it first", d.Name, d.Status)
		}
		return c, nil
	}
	if s.workflows == nil {
		return nil, invalid("workflows aren't available on this server")
	}
	tplName, err := s.workflows.TemplateInfo(ctx, orgID, *in.WorkflowTemplateID)
	if err != nil {
		return nil, invalid("choose one of this workspace's workflow templates")
	}
	_ = tplName
	return c, nil
}

// Create adds a routine owned by the caller. Viewers can't (the request
// middleware refuses their writes); anyone else can run agents on a
// schedule within what each agent's policy allows them.
func (s *Service) Create(ctx context.Context, a Actor, in Input) (*Routine, error) {
	if a.Role == actionpolicy.RoleViewer {
		return nil, ErrForbidden
	}
	c, err := s.validate(ctx, a.OrgID, &in)
	if err != nil {
		return nil, err
	}
	r := &Routine{OrgID: a.OrgID, OwnerID: a.UserID, Name: in.Name, AgentDefinitionID: in.AgentDefinitionID,
		WorkflowTemplateID: in.WorkflowTemplateID, TargetKind: TargetAgent, Instructions: in.Instructions,
		Schedule: in.Schedule, Destination: in.Destination, Status: StatusActive, RunOnce: in.RunOnce}
	if in.WorkflowTemplateID != nil {
		r.TargetKind = TargetWorkflow
	}
	if in.Paused {
		r.Status = StatusPaused
	}
	next := c.Next(s.now())
	r.NextRunAt = &next
	if err := s.store.Create(ctx, r); err != nil {
		return nil, err
	}
	s.write(ctx, a, "routine.created", r.ID, map[string]any{"name": r.Name, "target": r.TargetKind, "agent_definition_id": r.AgentDefinitionID, "workflow_template_id": r.WorkflowTemplateID, "schedule": r.Schedule})
	return s.store.Get(ctx, a.OrgID, r.ID)
}

// Update changes a routine (its owner, or an owner/admin).
func (s *Service) Update(ctx context.Context, a Actor, id uuid.UUID, in Input) (*Routine, error) {
	r, err := s.store.Get(ctx, a.OrgID, id)
	if err != nil {
		return nil, err
	}
	if !a.canChange(r) {
		return nil, ErrForbidden
	}
	c, err := s.validate(ctx, a.OrgID, &in)
	if err != nil {
		return nil, err
	}
	r.Name, r.AgentDefinitionID, r.WorkflowTemplateID, r.Instructions, r.Schedule, r.Destination =
		in.Name, in.AgentDefinitionID, in.WorkflowTemplateID, in.Instructions, in.Schedule, in.Destination
	r.TargetKind = TargetAgent
	if in.WorkflowTemplateID != nil {
		r.TargetKind = TargetWorkflow
	}
	r.RunOnce = in.RunOnce
	r.Status, r.PauseReason = StatusActive, ""
	if in.Paused {
		r.Status = StatusPaused
	}
	next := c.Next(s.now())
	r.NextRunAt = &next
	if err := s.store.Update(ctx, r); err != nil {
		return nil, err
	}
	s.write(ctx, a, "routine.updated", r.ID, map[string]any{"schedule": r.Schedule, "status": r.Status})
	return s.store.Get(ctx, a.OrgID, id)
}

// SetPaused pauses or resumes a routine. Resuming schedules the next slot
// from now: slots missed while paused don't run.
func (s *Service) SetPaused(ctx context.Context, a Actor, id uuid.UUID, paused bool) (*Routine, error) {
	r, err := s.store.Get(ctx, a.OrgID, id)
	if err != nil {
		return nil, err
	}
	if !a.canChange(r) {
		return nil, ErrForbidden
	}
	in := Input{Name: r.Name, AgentDefinitionID: r.AgentDefinitionID, WorkflowTemplateID: r.WorkflowTemplateID, Instructions: r.Instructions, Schedule: r.Schedule, Destination: r.Destination, Paused: paused}
	return s.Update(ctx, a, id, in)
}

// Delete removes a routine and its history.
func (s *Service) Delete(ctx context.Context, a Actor, id uuid.UUID) error {
	r, err := s.store.Get(ctx, a.OrgID, id)
	if err != nil {
		return err
	}
	if !a.canChange(r) {
		return ErrForbidden
	}
	if err := s.store.Delete(ctx, a.OrgID, id); err != nil {
		return err
	}
	s.write(ctx, a, "routine.deleted", id, map[string]any{"name": r.Name})
	return nil
}

// List returns the workspace's routines with their latest run.
func (s *Service) List(ctx context.Context, orgID uuid.UUID) ([]*Routine, error) {
	rs, err := s.store.List(ctx, orgID)
	if err != nil {
		return nil, err
	}
	for _, r := range rs {
		if runs, err := s.store.Runs(ctx, orgID, r.ID, 1); err == nil && len(runs) > 0 {
			r.LastRun = runs[0]
		}
	}
	return rs, nil
}

// Get returns one routine.
func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (*Routine, error) {
	return s.store.Get(ctx, orgID, id)
}

// Runs returns a routine's history.
func (s *Service) Runs(ctx context.Context, orgID, id uuid.UUID) ([]*Run, error) {
	if _, err := s.store.Get(ctx, orgID, id); err != nil {
		return nil, err
	}
	return s.store.Runs(ctx, orgID, id, 50)
}

// RunNow starts a routine immediately (its schedule is unchanged).
func (s *Service) RunNow(ctx context.Context, a Actor, id uuid.UUID) (*Run, error) {
	r, err := s.store.Get(ctx, a.OrgID, id)
	if err != nil {
		return nil, err
	}
	if !a.canChange(r) {
		return nil, ErrForbidden
	}
	now := s.now()
	run, _, err := s.store.ClaimRun(ctx, a.OrgID, r.ID, TriggerManual, now, now, RunQueued, "")
	if err != nil {
		return nil, err
	}
	s.write(ctx, a, "routine.run_requested", r.ID, map[string]any{"run_id": run.ID})
	s.start(ctx, r, run)
	return run, nil
}

// Tick does one scheduler pass for a workspace: start what is due, then
// settle runs that finished, failed to start, or took too long.
func (s *Service) Tick(ctx context.Context, orgID uuid.UUID) {
	now := s.now()
	due, err := s.store.Due(ctx, orgID, now)
	if err != nil {
		s.log.Warn("routines: load due", "org_id", orgID, "error", err)
	}
	for _, r := range due {
		s.fire(ctx, r, now)
	}
	s.settle(ctx, orgID, now)
}

func (s *Service) fire(ctx context.Context, r *Routine, now time.Time) {
	slot := *r.NextRunAt
	c, err := r.Schedule.Compile()
	if err != nil {
		_ = s.store.Pause(ctx, r.OrgID, r.ID, "its schedule is no longer valid: "+err.Error())
		return
	}
	next := c.Next(now) // missed slots collapse into one decision
	late := now.Sub(slot) > MissedGrace
	status, msg := RunQueued, ""
	if late {
		status = RunSkipped
		msg = fmt.Sprintf("missed: Breno wasn't running at %s", slot.In(c.loc).Format("Mon 2 Jan 15:04 MST"))
	}
	run, claimed, err := s.store.ClaimRun(ctx, r.OrgID, r.ID, TriggerSchedule, slot, now, status, msg)
	if err != nil {
		s.log.Warn("routines: claim", "routine_id", r.ID, "error", err)
		return
	}
	if err := s.store.Advance(ctx, r.OrgID, r.ID, slot, &next); err != nil {
		s.log.Warn("routines: advance", "routine_id", r.ID, "error", err)
	}
	if claimed && !late {
		s.start(ctx, r, run)
	}
	if claimed && r.RunOnce {
		_ = s.store.Pause(ctx, r.OrgID, r.ID, "one-time routine — it has run")
	}
}

// start launches the agent as the routine's owner, with their current role:
// the agent's policy decides what may run, exactly as for a manual launch.
func (s *Service) start(ctx context.Context, r *Routine, run *Run) {
	fail := func(reason string, pause bool) {
		_ = s.store.Finish(ctx, r.OrgID, run.ID, RunFailed, "", reason, nil, s.now())
		if pause {
			_ = s.store.Pause(ctx, r.OrgID, r.ID, reason)
		}
		s.tell(ctx, r, "Routine failed: "+r.Name, reason)
		s.writeSystem(ctx, r, "routine.run_failed", map[string]any{"run_id": run.ID, "error": reason, "paused": pause})
	}
	role, err := s.roles.MemberRole(ctx, r.OwnerID, r.OrgID)
	if err != nil || role == "" || role == actionpolicy.RoleViewer {
		fail("the routine's owner can no longer act in this workspace, so it was paused", true)
		return
	}
	loc, _ := time.LoadLocation(r.Timezone)
	if loc == nil {
		loc = time.UTC
	}
	goal := fmt.Sprintf("Routine %q, %s run for %s.\n\n%s", r.Name, run.Trigger, run.ScheduledFor.In(loc).Format("Mon 2 Jan 2006 15:04 MST"), r.Instructions)
	if r.TargetKind == TargetWorkflow {
		s.startWorkflow(ctx, r, run, goal, fail)
		return
	}
	inputs, _ := json.Marshal(map[string]any{"routine_id": r.ID, "run_id": run.ID, "scheduled_for": run.ScheduledFor})
	t, err := s.agents.Launch(ctx, r.OrgID, r.OwnerID, role, r.AgentDefinitionID, goal, inputs)
	if err != nil {
		// Problems that won't fix themselves pause the routine rather than
		// failing (and notifying) on every slot.
		permanent := errors.Is(err, agentdefs.ErrNotActive) || errors.Is(err, agentdefs.ErrLaunchDenied) ||
			errors.Is(err, agentdefs.ErrNotLaunchable) || errors.Is(err, agentdefs.ErrNotFound)
		msg := err.Error()
		if permanent {
			msg += " — the routine was paused"
		}
		fail(msg, permanent)
		return
	}
	if err := s.store.Started(ctx, r.OrgID, run.ID, t.ID, s.now()); err != nil {
		s.log.Warn("routines: mark started", "run_id", run.ID, "error", err)
	}
}

// startWorkflow submits one run of the routine's workflow template. The
// routine's instructions ride into the run context (every step can read
// them, and the HumanApproval gate shows them), and the run is attributed
// to the routine's owner like any manual launch.
func (s *Service) startWorkflow(ctx context.Context, r *Routine, run *Run, goal string, fail func(reason string, pause bool)) {
	if s.workflows == nil {
		fail("workflows aren't available on this server, so the routine was paused", true)
		return
	}
	wfRun, err := s.workflows.SubmitTemplate(ctx, r.OrgID, *r.WorkflowTemplateID,
		map[string]any{"routine_instructions": r.Instructions},
		map[string]any{"kind": "routine", "user_id": r.OwnerID, "routine_id": r.ID, "routine_run_id": run.ID, "goal": goal})
	if err != nil {
		// A template that is gone or has no published version won't fix
		// itself: pause the routine instead of failing every night.
		permanent := errors.Is(err, agentApp.ErrTemplateNotFound) || errors.Is(err, agentApp.ErrTemplateNotActive)
		msg := err.Error()
		if permanent {
			msg += " — the routine was paused"
		}
		fail(msg, permanent)
		return
	}
	if err := s.store.StartedWorkflow(ctx, r.OrgID, run.ID, wfRun.ID, s.now()); err != nil {
		s.log.Warn("routines: mark workflow started", "run_id", run.ID, "error", err)
	}
}

// settle closes open runs.
func (s *Service) settle(ctx context.Context, orgID uuid.UUID, now time.Time) {
	open, err := s.store.OpenRuns(ctx, orgID)
	if err != nil {
		s.log.Warn("routines: open runs", "org_id", orgID, "error", err)
		return
	}
	for _, run := range open {
		r, err := s.store.Get(ctx, orgID, run.RoutineID)
		if err != nil {
			continue
		}
		switch {
		case run.Status == RunQueued && now.Sub(run.CreatedAt) > StartTimeout:
			s.finishFailed(ctx, r, run, "the run didn't start")
		case run.Status == RunRunning && run.TaskID != nil:
			t, err := s.tasks.GetTask(ctx, orgID, *run.TaskID)
			if err != nil {
				continue
			}
			switch t.Status {
			case agentdomain.StatusSucceeded:
				s.finishSucceeded(ctx, r, run, t)
			case agentdomain.StatusFailed:
				msg := t.ErrorMsg
				if msg == "" {
					msg = "the agent failed"
				}
				s.finishFailed(ctx, r, run, msg)
			default:
				if run.StartedAt != nil && now.Sub(*run.StartedAt) > RunTimeout {
					s.finishFailed(ctx, r, run, "the agent didn't finish in time")
				}
			}
		case run.Status == RunRunning && run.WorkflowRunID != nil:
			// The workflow's own gates own the pacing: a run suspended at
			// its HumanApproval can wait days and that is normal, so there
			// is no routine-side timeout here.
			status, settled, err := s.workflows.TemplateRunState(ctx, orgID, *run.WorkflowRunID)
			if err != nil || !settled {
				continue
			}
			if status == string(agentdomain.RunFailed) {
				s.finishFailed(ctx, r, run, "the workflow run failed (see the workflow run for the failing step)")
			} else {
				s.finishSucceededWorkflow(ctx, r, run, status)
			}
		}
	}
}

func (s *Service) finishFailed(ctx context.Context, r *Routine, run *Run, reason string) {
	if err := s.store.Finish(ctx, r.OrgID, run.ID, RunFailed, "", reason, nil, s.now()); err != nil {
		return
	}
	s.tell(ctx, r, "Routine failed: "+r.Name, reason)
	s.writeSystem(ctx, r, "routine.run_failed", map[string]any{"run_id": run.ID, "error": reason})
}

func (s *Service) finishSucceeded(ctx context.Context, r *Routine, run *Run, t *agentdomain.Task) {
	var out struct {
		Result   string            `json:"result"`
		Summary  string            `json:"summary"`
		Outcomes []json.RawMessage `json:"action_outcomes"`
	}
	_ = json.Unmarshal(t.Outputs, &out)
	summary := out.Result
	if summary == "" {
		summary = out.Summary
	}
	outcomes, _ := json.Marshal(out.Outcomes)
	if err := s.store.Finish(ctx, r.OrgID, run.ID, RunSucceeded, summary, "", outcomes, s.now()); err != nil {
		return
	}
	s.writeSystem(ctx, r, "routine.run_succeeded", map[string]any{"run_id": run.ID, "task_id": t.ID})
	waiting := 0
	for _, o := range out.Outcomes {
		var oc struct {
			Status string `json:"status"`
		}
		if json.Unmarshal(o, &oc) == nil && oc.Status == "waiting_for_approval" {
			waiting++
		}
	}
	// Anything waiting for approval is worth a notification whatever the
	// destination: nothing happens until someone decides.
	if r.Destination != DestNotify && waiting == 0 {
		return
	}
	msg := summary
	if len(msg) > 600 {
		msg = msg[:600] + "…"
	}
	if waiting > 0 {
		msg = strings.TrimSpace(msg + fmt.Sprintf("\n\n%d proposed action%s waiting for approval.", waiting, plural(waiting)))
	}
	s.tell(ctx, r, "Routine: "+r.Name, msg)
}

func plural(n int) string {
	if n == 1 {
		return " is"
	}
	return "s are"
}

// The workflow settled its own outcome; the summary states what the
// scheduler actually knows — the run's result status — never a recap of
// steps it did not read.
func (s *Service) finishSucceededWorkflow(ctx context.Context, r *Routine, run *Run, status string) {
	summary := "the workflow run succeeded"
	if status != string(agentdomain.RunSucceeded) {
		summary = "the workflow run finished: " + status
	}
	if err := s.store.Finish(ctx, r.OrgID, run.ID, RunSucceeded, summary, "", nil, s.now()); err != nil {
		return
	}
	s.writeSystem(ctx, r, "routine.run_succeeded", map[string]any{"run_id": run.ID, "workflow_run_id": run.WorkflowRunID})
	if r.Destination == DestNotify {
		s.tell(ctx, r, "Routine: "+r.Name, summary+".")
	}
}

func (s *Service) tell(ctx context.Context, r *Routine, title, msg string) {
	if s.notify == nil {
		return
	}
	if err := s.notify.Notify(ctx, r.OrgID, r.OwnerID, title, msg); err != nil {
		s.log.Warn("routines: notify", "routine_id", r.ID, "error", err)
	}
}

func (s *Service) write(ctx context.Context, a Actor, act string, id uuid.UUID, details map[string]any) {
	if s.audit != nil {
		_ = s.audit.Write(ctx, a.OrgID, a.UserID, act, id.String(), details)
	}
}

func (s *Service) writeSystem(ctx context.Context, r *Routine, act string, details map[string]any) {
	if s.audit != nil {
		_ = s.audit.Write(ctx, r.OrgID, r.OwnerID, act, r.ID.String(), details)
	}
}
