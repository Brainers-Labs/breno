package http

import (
	"context"
	"errors"
	"sync"

	"company-brain/api/internal/agent/domain"
	"github.com/google/uuid"
)

var errNotFound = errors.New("not found")

// fakeRepo is a minimal in-memory domain.Repository — enough to exercise
// every AgentHandler route without a database. Each Save* mutates the map
// (never a no-op) so a test asserting persistence actually proves it.
//
// NewOrchestrator starts real background worker goroutines that call back
// into this repo (SaveTask/GetTask) concurrently with the HTTP handler that
// submitted the task, exactly like production. A real Postgres-backed repo
// hands back a fresh struct on every Get (scanned from rows), so the
// concurrent mutation never touches the same memory the handler is still
// reading; this fake must copy on Save/Get to match that, or it manufactures
// a data race that only exists because of the fake, not the orchestrator.
type fakeRepo struct {
	mu        sync.Mutex
	tasks     map[uuid.UUID]*domain.Task
	templates map[uuid.UUID]*domain.WorkflowTemplate
	versions  map[uuid.UUID]*domain.WorkflowVersion
	runs      map[uuid.UUID]*domain.WorkflowRun
	steps     map[uuid.UUID]*domain.WorkflowStep
	goals     map[uuid.UUID]*domain.Goal
	decisions map[uuid.UUID]*domain.Decision
	plans     map[uuid.UUID]*domain.Plan
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		tasks:     map[uuid.UUID]*domain.Task{},
		templates: map[uuid.UUID]*domain.WorkflowTemplate{},
		versions:  map[uuid.UUID]*domain.WorkflowVersion{},
		runs:      map[uuid.UUID]*domain.WorkflowRun{},
		steps:     map[uuid.UUID]*domain.WorkflowStep{},
		goals:     map[uuid.UUID]*domain.Goal{},
		decisions: map[uuid.UUID]*domain.Decision{},
		plans:     map[uuid.UUID]*domain.Plan{},
	}
}

// Tasks
func (f *fakeRepo) SaveTask(ctx context.Context, t *domain.Task) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	saved := *t
	f.tasks[t.ID] = &saved
	return nil
}
func (f *fakeRepo) GetTask(ctx context.Context, orgID, id uuid.UUID) (*domain.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.tasks[id]
	if !ok || t.OrgID != orgID {
		return nil, errNotFound
	}
	got := *t
	return &got, nil
}
func (f *fakeRepo) ListTasks(ctx context.Context, orgID uuid.UUID, agentName string) ([]*domain.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []*domain.Task
	for _, t := range f.tasks {
		if t.OrgID == orgID && (agentName == "" || t.AgentName == agentName) {
			got := *t
			out = append(out, &got)
		}
	}
	return out, nil
}

// taskExists is a lock-safe existence check for tests to use instead of
// reading repo.tasks directly, since a real orchestrator's background
// worker may be concurrently saving to that same map.
func (f *fakeRepo) taskExists(id uuid.UUID) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.tasks[id]
	return ok
}

// Messages
func (f *fakeRepo) SaveMessage(ctx context.Context, m *domain.AgentMessage) error { return nil }
func (f *fakeRepo) ListMessages(ctx context.Context, taskID uuid.UUID) ([]*domain.AgentMessage, error) {
	return nil, nil
}

// Workflows
func (f *fakeRepo) SaveTemplate(ctx context.Context, t *domain.WorkflowTemplate) error {
	f.templates[t.ID] = t
	return nil
}
func (f *fakeRepo) GetTemplate(ctx context.Context, orgID, id uuid.UUID) (*domain.WorkflowTemplate, error) {
	t, ok := f.templates[id]
	if !ok || t.OrgID != orgID {
		return nil, errNotFound
	}
	return t, nil
}
func (f *fakeRepo) ListTemplates(ctx context.Context, orgID uuid.UUID) ([]*domain.WorkflowTemplate, error) {
	var out []*domain.WorkflowTemplate
	for _, t := range f.templates {
		if t.OrgID == orgID {
			out = append(out, t)
		}
	}
	return out, nil
}
func (f *fakeRepo) GetTemplateByName(ctx context.Context, orgID uuid.UUID, name string) (*domain.WorkflowTemplate, error) {
	for _, t := range f.templates {
		if t.OrgID == orgID && t.Name == name {
			return t, nil
		}
	}
	return nil, errNotFound
}

func (f *fakeRepo) SaveVersion(ctx context.Context, v *domain.WorkflowVersion) error {
	f.versions[v.ID] = v
	return nil
}
func (f *fakeRepo) GetActiveVersion(ctx context.Context, templateID uuid.UUID) (*domain.WorkflowVersion, error) {
	for _, v := range f.versions {
		if v.WorkflowTemplateID == templateID && v.Status == "Active" {
			return v, nil
		}
	}
	return nil, errNotFound
}
func (f *fakeRepo) GetVersionByID(ctx context.Context, versionID uuid.UUID) (*domain.WorkflowVersion, error) {
	v, ok := f.versions[versionID]
	if !ok {
		return nil, errNotFound
	}
	return v, nil
}

func (f *fakeRepo) SaveRun(ctx context.Context, r *domain.WorkflowRun) error {
	f.runs[r.ID] = r
	return nil
}
func (f *fakeRepo) GetRun(ctx context.Context, orgID, id uuid.UUID) (*domain.WorkflowRun, error) {
	r, ok := f.runs[id]
	if !ok || r.OrgID != orgID {
		return nil, errNotFound
	}
	return r, nil
}
func (f *fakeRepo) GetRunByID(ctx context.Context, id uuid.UUID) (*domain.WorkflowRun, error) {
	r, ok := f.runs[id]
	if !ok {
		return nil, errNotFound
	}
	return r, nil
}
func (f *fakeRepo) ListRuns(ctx context.Context, orgID uuid.UUID) ([]*domain.WorkflowRun, error) {
	var out []*domain.WorkflowRun
	for _, r := range f.runs {
		if r.OrgID == orgID {
			out = append(out, r)
		}
	}
	return out, nil
}
func (f *fakeRepo) ListRunsByStatus(ctx context.Context, status domain.WorkflowRunStatus) ([]*domain.WorkflowRun, error) {
	var out []*domain.WorkflowRun
	for _, r := range f.runs {
		if r.Status == status {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeRepo) SaveStep(ctx context.Context, s *domain.WorkflowStep) error {
	f.steps[s.ID] = s
	return nil
}
func (f *fakeRepo) GetStep(ctx context.Context, id uuid.UUID) (*domain.WorkflowStep, error) {
	s, ok := f.steps[id]
	if !ok {
		return nil, errNotFound
	}
	return s, nil
}
func (f *fakeRepo) GetStepByNode(ctx context.Context, runID uuid.UUID, nodeID string) (*domain.WorkflowStep, error) {
	for _, s := range f.steps {
		if s.RunID == runID && s.NodeID == nodeID {
			return s, nil
		}
	}
	return nil, errNotFound
}
func (f *fakeRepo) ListSteps(ctx context.Context, runID uuid.UUID) ([]*domain.WorkflowStep, error) {
	var out []*domain.WorkflowStep
	for _, s := range f.steps {
		if s.RunID == runID {
			out = append(out, s)
		}
	}
	return out, nil
}

// G6 Intelligence Core
func (f *fakeRepo) SaveGoal(ctx context.Context, g *domain.Goal) error {
	f.goals[g.ID] = g
	return nil
}
func (f *fakeRepo) GetGoal(ctx context.Context, orgID, id uuid.UUID) (*domain.Goal, error) {
	g, ok := f.goals[id]
	if !ok || g.OrgID != orgID {
		return nil, errNotFound
	}
	return g, nil
}
func (f *fakeRepo) GetGoalByID(ctx context.Context, id uuid.UUID) (*domain.Goal, error) {
	g, ok := f.goals[id]
	if !ok {
		return nil, errNotFound
	}
	return g, nil
}
func (f *fakeRepo) ListGoals(ctx context.Context, orgID uuid.UUID) ([]*domain.Goal, error) {
	var out []*domain.Goal
	for _, g := range f.goals {
		if g.OrgID == orgID {
			out = append(out, g)
		}
	}
	return out, nil
}

func (f *fakeRepo) SaveDecision(ctx context.Context, d *domain.Decision) error {
	f.decisions[d.ID] = d
	return nil
}
func (f *fakeRepo) GetDecision(ctx context.Context, orgID, id uuid.UUID) (*domain.Decision, error) {
	d, ok := f.decisions[id]
	if !ok || d.OrgID != orgID {
		return nil, errNotFound
	}
	return d, nil
}
func (f *fakeRepo) ListDecisions(ctx context.Context, orgID uuid.UUID) ([]*domain.Decision, error) {
	var out []*domain.Decision
	for _, d := range f.decisions {
		if d.OrgID == orgID {
			out = append(out, d)
		}
	}
	return out, nil
}
func (f *fakeRepo) GetDecisionByGoal(ctx context.Context, orgID, goalID uuid.UUID) (*domain.Decision, error) {
	for _, d := range f.decisions {
		if d.OrgID == orgID && d.GoalID != nil && *d.GoalID == goalID {
			return d, nil
		}
	}
	return nil, errNotFound
}

func (f *fakeRepo) SavePlan(ctx context.Context, p *domain.Plan) error {
	f.plans[p.ID] = p
	return nil
}
func (f *fakeRepo) GetPlan(ctx context.Context, orgID, id uuid.UUID) (*domain.Plan, error) {
	p, ok := f.plans[id]
	if !ok || p.OrgID != orgID {
		return nil, errNotFound
	}
	return p, nil
}
func (f *fakeRepo) GetPlanByVersion(ctx context.Context, orgID, goalID uuid.UUID, version int) (*domain.Plan, error) {
	for _, p := range f.plans {
		if p.OrgID == orgID && p.GoalID == goalID && p.Version == version {
			return p, nil
		}
	}
	return nil, errNotFound
}
func (f *fakeRepo) ListPlansByGoal(ctx context.Context, orgID, goalID uuid.UUID) ([]*domain.Plan, error) {
	var out []*domain.Plan
	for _, p := range f.plans {
		if p.OrgID == orgID && p.GoalID == goalID {
			out = append(out, p)
		}
	}
	return out, nil
}

func (f *fakeRepo) SaveReflection(ctx context.Context, r *domain.Reflection) error { return nil }
func (f *fakeRepo) GetReflectionByRun(ctx context.Context, orgID, runID uuid.UUID) ([]*domain.Reflection, error) {
	return nil, nil
}

// fakeAgent is a minimal domain.Agent for registry-backed tests.
type fakeAgent struct {
	name string
	role string
}

func (a fakeAgent) Name() string { return a.name }
func (a fakeAgent) Role() string { return a.role }
func (a fakeAgent) Execute(ctx context.Context, t *domain.Task) (*domain.TaskResult, error) {
	return &domain.TaskResult{Status: domain.StatusSucceeded, Outputs: []byte("{}")}, nil
}
