package agentdefs

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"testing"

	"company-brain/api/internal/actions"
	agentdomain "company-brain/api/internal/agent/domain"
	"company-brain/api/internal/approvals"
	"company-brain/api/internal/governance/actionpolicy"
	"company-brain/api/internal/mcpgateway"
	"company-brain/api/internal/skills"

	"github.com/google/uuid"
)

// memRepo mirrors the Postgres repository's org scoping and versioning.
type memRepo struct {
	mu   sync.Mutex
	defs map[uuid.UUID]*Definition
	vers map[uuid.UUID][]*Version
}

func newMemRepo() *memRepo {
	return &memRepo{defs: map[uuid.UUID]*Definition{}, vers: map[uuid.UUID][]*Version{}}
}

func (m *memRepo) Create(_ context.Context, d *Definition, v *Version) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, x := range m.defs {
		if x.OrgID == d.OrgID && x.Status != StatusArchived && strings.EqualFold(x.Name, d.Name) {
			return ErrNameTaken
		}
	}
	c := *d
	c.Version = nil
	m.defs[d.ID] = &c
	m.vers[d.ID] = []*Version{v}
	return nil
}

func (m *memRepo) Get(_ context.Context, orgID, id uuid.UUID) (*Definition, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.defs[id]
	if !ok || d.OrgID != orgID {
		return nil, ErrNotFound
	}
	c := *d
	c.Version = m.vers[id][c.CurrentVersion-1]
	return &c, nil
}

func (m *memRepo) List(ctx context.Context, orgID uuid.UUID, includeArchived bool) ([]*Definition, error) {
	var out []*Definition
	m.mu.Lock()
	ids := []uuid.UUID{}
	for id, d := range m.defs {
		if d.OrgID == orgID && (includeArchived || d.Status != StatusArchived) {
			ids = append(ids, id)
		}
	}
	m.mu.Unlock()
	for _, id := range ids {
		d, _ := m.Get(ctx, orgID, id)
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (m *memRepo) AddVersion(ctx context.Context, orgID, id uuid.UUID, name, description, avatar, visibility string, v *Version) (*Definition, error) {
	m.mu.Lock()
	d, ok := m.defs[id]
	if !ok || d.OrgID != orgID || d.Status == StatusArchived {
		m.mu.Unlock()
		return nil, ErrNotFound
	}
	d.CurrentVersion++
	d.Name, d.Description, d.Avatar, d.Visibility = name, description, avatar, visibility
	v.Version = d.CurrentVersion
	m.vers[id] = append(m.vers[id], v)
	m.mu.Unlock()
	return m.Get(ctx, orgID, id)
}

func (m *memRepo) SetStatus(_ context.Context, orgID, id uuid.UUID, status string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.defs[id]
	if !ok || d.OrgID != orgID || d.Status == StatusArchived {
		return ErrNotFound
	}
	d.Status = status
	return nil
}

func (m *memRepo) GetVersion(_ context.Context, orgID, id uuid.UUID, version int) (*Version, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.defs[id]
	if !ok || d.OrgID != orgID || version < 1 || version > len(m.vers[id]) {
		return nil, ErrNotFound
	}
	return m.vers[id][version-1], nil
}

func (m *memRepo) ListVersions(_ context.Context, orgID, id uuid.UUID) ([]*Version, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]*Version{}, m.vers[id]...), nil
}

type fakeLauncher struct{ tasks []*agentdomain.Task }

func (f *fakeLauncher) SubmitGovernedTask(_ context.Context, orgID, userID, defID uuid.UUID, version int, runtime, goal string, inputs json.RawMessage) (*agentdomain.Task, error) {
	t := &agentdomain.Task{ID: uuid.New(), OrgID: orgID, UserID: &userID, AgentDefinitionID: &defID, AgentVersion: &version, AgentName: runtime, Goal: goal, Inputs: inputs}
	f.tasks = append(f.tasks, t)
	return t, nil
}

type auditLog struct{ events []string }

func (a *auditLog) Write(_ context.Context, _, _ uuid.UUID, act string, _ uuid.UUID, outcome string, _ map[string]any) error {
	a.events = append(a.events, act+":"+outcome)
	return nil
}

var ctx = context.Background()

func reporterSpec() Spec {
	return Spec{Name: "Weekly reporter", Runtime: RuntimeCustom, Instructions: "Post the weekly summary to #team on Fridays.", ToolGrants: []string{"slack:slack_post"}}
}

func TestOnlyAdminsDefineAgents(t *testing.T) {
	svc := NewService(newMemRepo(), nil, nil)
	org := uuid.New()
	if _, err := svc.Create(ctx, org, uuid.New(), "member", reporterSpec()); !errors.Is(err, ErrForbidden) {
		t.Fatalf("member create err = %v", err)
	}
	d, err := svc.Create(ctx, org, uuid.New(), "admin", reporterSpec())
	if err != nil {
		t.Fatal(err)
	}
	if d.Version.MaxRisk != actionpolicy.RiskHigh || d.Version.ApprovalPolicy[actionpolicy.RiskMedium] != actionpolicy.Approve {
		t.Fatalf("default preset should be supervised: %+v", d.Version)
	}
	if _, err := svc.Create(ctx, org, uuid.New(), "owner", reporterSpec()); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("duplicate name err = %v", err)
	}
}

func TestSpecValidation(t *testing.T) {
	svc := NewService(newMemRepo(), nil, nil)
	org := uuid.New()
	bad := []Spec{
		{Name: "x", Runtime: "Shell"},
		{Name: "x", Runtime: RuntimeCustom},
		{Name: "x", Runtime: "SearchAgent", ToolGrants: []string{"slack:slack_post"}},
		{Name: "x", Runtime: RuntimeCustom, Instructions: "go", ToolGrants: []string{"bank:wire"}},
		{Name: "x", Runtime: RuntimeCustom, Instructions: "go", ApprovalPolicy: map[string]string{"critical": "allow"}},
		{Name: "", Runtime: RuntimeCustom, Instructions: "go"},
	}
	for i, s := range bad {
		if _, err := svc.Create(ctx, org, uuid.New(), "owner", s); !errors.Is(err, ErrInvalid) {
			t.Errorf("spec %d: err = %v, want ErrInvalid", i, err)
		}
	}
}

func TestUpdateCreatesVersionsAndKeepsHistory(t *testing.T) {
	audit := &auditLog{}
	svc := NewService(newMemRepo(), audit, nil)
	org, admin := uuid.New(), uuid.New()
	d, _ := svc.Create(ctx, org, admin, "owner", reporterSpec())
	spec := reporterSpec()
	spec.Preset = actionpolicy.PresetTrusted
	d2, err := svc.Update(ctx, org, admin, "admin", d.ID, spec)
	if err != nil {
		t.Fatal(err)
	}
	if d2.CurrentVersion != 2 || d2.Version.ApprovalPolicy[actionpolicy.RiskMedium] != actionpolicy.Allow {
		t.Fatalf("v2 = %+v", d2.Version)
	}
	v1, _ := svc.repo.GetVersion(ctx, org, d.ID, 1)
	if v1.ApprovalPolicy[actionpolicy.RiskMedium] != actionpolicy.Approve {
		t.Fatal("older versions are immutable")
	}
	spec.Runtime = "SearchAgent"
	if _, err := svc.Update(ctx, org, admin, "admin", d.ID, spec); !errors.Is(err, ErrInvalid) {
		t.Fatal("runtime can't change")
	}
	if _, err := svc.Update(ctx, uuid.New(), admin, "admin", d.ID, reporterSpec()); !errors.Is(err, ErrNotFound) {
		t.Fatal("other workspaces can't edit it")
	}
	if len(audit.events) != 2 || audit.events[1] != "agent.updated:success" {
		t.Fatalf("audit = %v", audit.events)
	}
}

func TestLaunchRespectsStatusAndPolicy(t *testing.T) {
	svc := NewService(newMemRepo(), &auditLog{}, nil)
	l := &fakeLauncher{}
	svc.SetLauncher(l)
	org, admin, member := uuid.New(), uuid.New(), uuid.New()
	d, _ := svc.Create(ctx, org, admin, "owner", reporterSpec())

	task, err := svc.Launch(ctx, org, member, "member", d.ID, "Post the summary", nil)
	if err != nil {
		t.Fatal(err)
	}
	if *task.AgentVersion != 1 || *task.AgentDefinitionID != d.ID || task.AgentName != RuntimeCustom {
		t.Fatalf("task not pinned to the version: %+v", task)
	}
	if _, err := svc.Launch(ctx, org, member, "viewer", d.ID, "x", nil); !errors.Is(err, ErrLaunchDenied) {
		t.Fatalf("viewer launch err = %v", err)
	}
	_, _ = svc.SetStatus(ctx, org, admin, "owner", d.ID, StatusPaused)
	if _, err := svc.Launch(ctx, org, member, "member", d.ID, "x", nil); !errors.Is(err, ErrNotActive) {
		t.Fatalf("paused launch err = %v", err)
	}
	if _, err := svc.Launch(ctx, uuid.New(), member, "member", d.ID, "x", nil); !errors.Is(err, ErrNotFound) {
		t.Fatal("other workspaces can't run it")
	}
}

// End to end through the real actions + approvals services: a supervised
// custom agent's Slack post waits for approval, a Jira proposal it wasn't
// granted is denied, and an admin's approval executes the post.
type roles map[uuid.UUID]string

func (r roles) MemberRole(_ context.Context, userID, _ uuid.UUID) (string, error) {
	return r[userID], nil
}

type slackStub struct{ calls int }

func (s *slackStub) SupportsAction(a string) bool { return a == "slack_post" }
func (s *slackStub) ExecuteAction(context.Context, uuid.UUID, uuid.UUID, string, json.RawMessage) (json.RawMessage, error) {
	s.calls++
	return json.RawMessage(`{"ok":true}`), nil
}

type actionsRepo struct {
	mu sync.Mutex
	m  map[uuid.UUID]*actions.Action
}

func (r *actionsRepo) Create(_ context.Context, a *actions.Action) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := *a
	r.m[a.ID] = &c
	return nil
}
func (r *actionsRepo) Get(_ context.Context, id uuid.UUID) (*actions.Action, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.m[id]
	if !ok {
		return nil, actions.ErrActionNotFound
	}
	c := *a
	return &c, nil
}
func (r *actionsRepo) GetInOrg(ctx context.Context, orgID, id uuid.UUID) (*actions.Action, error) {
	a, err := r.Get(ctx, id)
	if err != nil || a.WorkspaceID != orgID {
		return nil, actions.ErrActionNotFound
	}
	return a, nil
}
func (r *actionsRepo) SetApproval(_ context.Context, _, id, ap uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.m[id].ApprovalID = &ap
	return nil
}
func (r *actionsRepo) UpdateStatus(_ context.Context, id uuid.UUID, s actions.Status, res json.RawMessage) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.m[id].Status = s
	return nil
}
func (r *actionsRepo) ListByWorkspace(context.Context, uuid.UUID) ([]*actions.Action, error) {
	return nil, nil
}
func (r *actionsRepo) ListByActor(context.Context, uuid.UUID) ([]*actions.Action, error) {
	return nil, nil
}

func TestProposalsFlowThroughPolicyAndApprovals(t *testing.T) {
	org, admin, member := uuid.New(), uuid.New(), uuid.New()
	ap := approvals.NewService(approvals.NewMemoryRepository(), nil, nil)
	actRepo := &actionsRepo{m: map[uuid.UUID]*actions.Action{}}
	actSvc := actions.NewService(actRepo, roles{admin: "admin", member: "member"}, nil, nil, ap, nil)
	ap.Handle(approvals.SubjectAction, actSvc)
	slack := &slackStub{}
	actSvc.RegisterExecutor("slack", slack)

	svc := NewService(newMemRepo(), nil, nil)
	svc.SetLauncher(&fakeLauncher{})
	svc.SetProposer(actSvc)
	d, _ := svc.Create(ctx, org, admin, "owner", reporterSpec())
	task, _ := svc.Launch(ctx, org, member, "member", d.ID, "Post the summary", nil)

	outcomes := svc.HandleProposals(ctx, task, []agentdomain.ActionProposal{
		{ConnectorKey: "slack", Action: "slack_post", Payload: json.RawMessage(`{"channel":"#team","text":"Summary"}`), Reason: "Friday"},
		{ConnectorKey: "jira", Action: "jira_issue_create", Payload: json.RawMessage(`{"summary":"x"}`)},
	})
	if len(outcomes) != 2 || outcomes[0].Status != "waiting_for_approval" || outcomes[0].ApprovalID == nil {
		t.Fatalf("slack outcome = %+v", outcomes)
	}
	if outcomes[1].Status != "denied" || !strings.Contains(outcomes[1].Reason, "isn't granted") {
		t.Fatalf("jira outcome = %+v", outcomes[1])
	}
	if slack.calls != 0 {
		t.Fatal("nothing runs before approval")
	}

	res, err := ap.Decide(ctx, org, *outcomes[0].ApprovalID, admin, "admin", true, "")
	if err != nil || res.SubjectError != "" {
		t.Fatalf("approve: %v %+v", err, res)
	}
	a, _ := actRepo.Get(ctx, *outcomes[0].ActionID)
	if a.Status != actions.StatusExecuted || slack.calls != 1 || *a.AgentVersion != 1 {
		t.Fatalf("approved proposal should run under v1: %+v calls=%d", a, slack.calls)
	}

	// Pausing the agent stops proposals from a run that is still finishing.
	_, _ = svc.SetStatus(ctx, org, admin, "owner", d.ID, StatusPaused)
	late := svc.HandleProposals(ctx, task, []agentdomain.ActionProposal{{ConnectorKey: "slack", Action: "slack_post"}})
	if late[0].Status != "denied" {
		t.Fatal("a paused agent's proposals must not go through")
	}
}

type mcpCatalog []mcpgateway.EnabledTool

func (c mcpCatalog) EnabledTools(context.Context, uuid.UUID) ([]mcpgateway.EnabledTool, error) {
	return c, nil
}

// Custom agents can be granted the workspace's enabled MCP tools (and only
// those), and their runtime gets each tool's description and schema.
func TestMCPGrants(t *testing.T) {
	svc := NewService(newMemRepo(), &auditLog{}, nil)
	org, user := uuid.New(), uuid.New()
	spec := Spec{Name: "Triage", Runtime: RuntimeCustom, Instructions: "File issues for bugs.",
		ToolGrants: []string{"mcp:tracker/create_issue"}}

	if _, err := svc.Create(context.Background(), org, user, "owner", spec); !errors.Is(err, ErrInvalid) {
		t.Fatalf("grant of a tool that isn't enabled: %v", err)
	}
	svc.SetMCP(mcpCatalog{{Key: "mcp:tracker/create_issue", Server: "tracker", Tool: "create_issue",
		Description: "Create an issue", InputSchema: json.RawMessage(`{"type":"object"}`), Risk: "medium"}})
	d, err := svc.Create(context.Background(), org, user, "owner", spec)
	if err != nil {
		t.Fatal(err)
	}
	v, err := svc.VersionFor(context.Background(), org, d.ID, 1)
	if err != nil || v.ToolDocs["mcp:tracker/create_issue"].Description != "Create an issue" {
		t.Fatalf("version %+v %v", v, err)
	}
	spec.ToolGrants = []string{"mcp:tracker/delete_everything"}
	if _, err := svc.Update(context.Background(), org, user, "owner", d.ID, spec); !errors.Is(err, ErrInvalid) {
		t.Fatalf("update with a tool that isn't enabled: %v", err)
	}
}

type skillSource map[uuid.UUID]skills.ApprovedSkill

func (s skillSource) Approved(_ context.Context, _ uuid.UUID, ids []uuid.UUID, strict bool) ([]skills.ApprovedSkill, error) {
	out := []skills.ApprovedSkill{}
	for _, id := range ids {
		sk, ok := s[id]
		if !ok {
			if strict {
				return nil, errors.New("invalid skill: \"Draft only\" has no approved version yet")
			}
			continue
		}
		out = append(out, sk)
	}
	return out, nil
}

// Custom agents follow approved skills only, and only with the tools those
// skills use; the runtime gets each skill's approved procedure.
func TestAgentsFollowApprovedSkills(t *testing.T) {
	svc := NewService(newMemRepo(), &auditLog{}, nil)
	org, user := uuid.New(), uuid.New()
	refunds, draft := uuid.New(), uuid.New()
	svc.SetSkills(skillSource{refunds: {ID: refunds, Name: "Refunds", Version: 3, Content: skills.Content{
		Purpose: "Handle refunds", Steps: []skills.Step{{Text: "File the ticket", Tool: "jira:jira_issue_create"}},
		RequiredTools: []string{"jira:jira_issue_create"}}}})
	spec := Spec{Name: "Support", Runtime: RuntimeCustom, Instructions: "Help customers.", SkillIDs: []uuid.UUID{draft}}

	if _, err := svc.Create(context.Background(), org, user, "owner", spec); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a draft skill can't be attached: %v", err)
	}
	spec.SkillIDs = []uuid.UUID{refunds}
	if _, err := svc.Create(context.Background(), org, user, "owner", spec); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "jira:jira_issue_create") {
		t.Fatalf("a skill's tools must be granted: %v", err)
	}
	spec.ToolGrants = []string{"jira:jira_issue_create"}
	d, err := svc.Create(context.Background(), org, user, "owner", spec)
	if err != nil {
		t.Fatal(err)
	}
	v, err := svc.VersionFor(context.Background(), org, d.ID, 1)
	if err != nil || len(v.Skills) != 1 || v.Skills[0].Version != 3 || !strings.Contains(v.Skills[0].Text, "File the ticket [tool: jira:jira_issue_create]") {
		t.Fatalf("version %+v %v", v, err)
	}
	spec.Runtime = "SearchAgent"
	if _, err := svc.Create(context.Background(), org, user, "owner", Spec{Name: "Searcher", Runtime: "SearchAgent", SkillIDs: []uuid.UUID{refunds}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("only custom agents follow skills: %v", err)
	}
}
