package actions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"company-brain/api/internal/approvals"
	"company-brain/api/internal/governance/actionpolicy"
	"company-brain/api/internal/workspace"

	"github.com/google/uuid"
)

// fakes

// fakeMembership: members maps "user:workspace" → member; roles overrides
// the role (default "member").
type fakeMembership struct {
	members map[string]bool
	roles   map[string]string
}

func (f *fakeMembership) MemberRole(_ context.Context, userID, workspaceID uuid.UUID) (string, error) {
	k := userID.String() + ":" + workspaceID.String()
	if !f.members[k] {
		return "", nil
	}
	if r := f.roles[k]; r != "" {
		return r, nil
	}
	return "member", nil
}

type fakeWorkspaceReader struct {
	workspaces map[uuid.UUID]workspace.Workspace
}

type fakeLabelEnforcer struct {
	deny bool
}

func (f *fakeLabelEnforcer) EnforceRead(_ context.Context, _, _ uuid.UUID, _ []uuid.UUID, sens string) error {
	if f.deny && sens == "confidential" {
		return fmt.Errorf("forbidden: sensitivity %q not granted", sens)
	}
	return nil
}

type fakeAudit struct {
	entries []auditEntry
}
type auditEntry struct {
	wsID, actorID               uuid.UUID
	action, resourceID, outcome string
	details                     map[string]any
}

func (f *fakeAudit) WriteAudit(_ context.Context, wsID, actorID uuid.UUID, act, resourceID, outcome string, details map[string]any) error {
	f.entries = append(f.entries, auditEntry{wsID, actorID, act, resourceID, outcome, details})
	return nil
}

func (f *fakeAudit) last(act, outcome string) *auditEntry {
	for i := len(f.entries) - 1; i >= 0; i-- {
		if f.entries[i].action == act && f.entries[i].outcome == outcome {
			return &f.entries[i]
		}
	}
	return nil
}

// fakeWorkflow records approval notifications.
type fakeWorkflow struct {
	called int
}

func (f *fakeWorkflow) ApprovalNeeded(_ context.Context, _ *Action, _ *approvals.Approval) error {
	f.called++
	return nil
}

type fakeExecutor struct {
	supports bool
	result   json.RawMessage
	err      error
	calls    int
}

func (f *fakeExecutor) SupportsAction(action string) bool {
	return f.supports && action == "slack_post"
}
func (f *fakeExecutor) ExecuteAction(_ context.Context, _, _ uuid.UUID, action string, payload json.RawMessage) (json.RawMessage, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	if f.result != nil {
		return f.result, nil
	}
	return json.RawMessage(`{"ok":true,"stub":true}`), nil
}

type memRepo struct {
	store map[uuid.UUID]*Action
}

func newMemRepo() *memRepo { return &memRepo{store: make(map[uuid.UUID]*Action)} }
func (m *memRepo) Create(_ context.Context, a *Action) error {
	c := *a
	m.store[a.ID] = &c
	return nil
}
func (m *memRepo) Get(_ context.Context, id uuid.UUID) (*Action, error) {
	a, ok := m.store[id]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	c := *a
	return &c, nil
}
func (m *memRepo) GetInOrg(_ context.Context, orgID, id uuid.UUID) (*Action, error) {
	a, ok := m.store[id]
	if !ok || a.WorkspaceID != orgID {
		return nil, ErrActionNotFound
	}
	c := *a
	return &c, nil
}
func (m *memRepo) SetApproval(_ context.Context, orgID, id, approvalID uuid.UUID) error {
	a, ok := m.store[id]
	if !ok || a.WorkspaceID != orgID {
		return ErrActionNotFound
	}
	a.ApprovalID = &approvalID
	return nil
}
func (m *memRepo) UpdateStatus(_ context.Context, id uuid.UUID, status Status, result json.RawMessage) error {
	a, ok := m.store[id]
	if !ok {
		return fmt.Errorf("not found")
	}
	a.Status = status
	if result != nil {
		a.Result = result
	}
	return nil
}
func (m *memRepo) ListByWorkspace(_ context.Context, workspaceID uuid.UUID) ([]*Action, error) {
	var out []*Action
	for _, a := range m.store {
		if a.WorkspaceID == workspaceID {
			c := *a
			out = append(out, &c)
		}
	}
	return out, nil
}
func (m *memRepo) ListByActor(_ context.Context, actorID uuid.UUID) ([]*Action, error) {
	var out []*Action
	for _, a := range m.store {
		if a.ActorID == actorID {
			c := *a
			out = append(out, &c)
		}
	}
	return out, nil
}

func mustUUID() uuid.UUID { return uuid.New() }

// setupService wires the service to a real approvals.Service (in-memory).
func setupService(members map[string]bool, _ map[uuid.UUID]workspace.Workspace, labelDeny bool, audit *fakeAudit, wf *fakeWorkflow) (*Service, *memRepo, *fakeAudit) {
	svc, repo, audit, _ := setupGoverned(&fakeMembership{members: members}, labelDeny, audit, wf)
	return svc, repo, audit
}

func setupGoverned(ms *fakeMembership, labelDeny bool, audit *fakeAudit, wf *fakeWorkflow) (*Service, *memRepo, *fakeAudit, *approvals.Service) {
	repo := newMemRepo()
	if audit == nil {
		audit = &fakeAudit{}
	}
	ap := approvals.NewService(approvals.NewMemoryRepository(), nil, nil)
	svc := NewService(repo, ms, &fakeLabelEnforcer{deny: labelDeny}, audit, ap, nil)
	ap.Handle(approvals.SubjectAction, svc)
	if wf != nil {
		svc.SetNotifier(wf)
	}
	return svc, repo, audit, ap
}

func TestSupportsActionViaService(t *testing.T) {
	if !SupportsAction("slack", "slack_post") {
		t.Fatal("slack_post should be supported")
	}
}

// One product: any workspace may use any catalogued tool; only actions
// outside the catalog are refused (and audited).
func TestRequestActionUnknownToolDenied(t *testing.T) {
	wsID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: wsID, Name: "solo"}
	members := map[string]bool{actor.String() + ":" + wsID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{wsID: ws}
	svc, _, audit := setupService(members, wsMap, false, nil, nil)
	if _, err := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", json.RawMessage(`{"text":"Proposal ready"}`)); err != nil {
		t.Fatalf("a solo workspace may post to Slack: %v", err)
	}
	_, err := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_delete_everything", json.RawMessage(`{}`))
	if err != ErrToolNotAllowedForWorkspace {
		t.Fatalf("want ErrToolNotAllowed got %v", err)
	}
	last := audit.entries[len(audit.entries)-1]
	if last.outcome != "denied" {
		t.Fatalf("audit denied missing %+v", audit.entries)
	}
}

func TestRequestActionOrgSlackSuccess(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Name: "org"}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	audit := &fakeAudit{}
	wf := &fakeWorkflow{}
	svc, _, _ := setupService(members, wsMap, false, audit, wf)
	payload := json.RawMessage(`{"text":"Proposal ready for Acme"}`)
	a, err := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", payload)
	if err != nil {
		t.Fatalf("request should succeed: %v", err)
	}
	if a.WorkspaceID != orgID || a.ActorID != actor {
		t.Fatal("workspace/actor mismatch")
	}
	if a.ConnectorKey != "slack" || a.ActionName != "slack_post" {
		t.Fatal("connector/action mismatch")
	}
	if len(audit.entries) == 0 || audit.entries[0].action != "action.requested" {
		t.Fatalf("audit requested missing %+v", audit.entries)
	}
	if a.Status != StatusRequiresApproval || a.ApprovalID == nil || a.Risk != "medium" {
		t.Fatalf("a person's Slack post waits for their confirmation: %+v", a)
	}
}

func TestConfirmActionSameActorCheck(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	other := mustUUID()
	ws := workspace.Workspace{ID: orgID, Name: "org"}
	members := map[string]bool{
		actor.String() + ":" + orgID.String(): true,
		other.String() + ":" + orgID.String(): true,
	}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	svc, _, _ := setupService(members, wsMap, false, nil, nil)
	a, _ := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", json.RawMessage(`{"text":"Proposal ready"}`))
	_, err := svc.ConfirmAction(context.Background(), a.ID, other)
	if err != ErrNotOwner {
		t.Fatalf("want ErrNotOwner got %v", err)
	}
}

func TestConfirmActionStillMemberCheck(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Name: "org"}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	svc, repo, _ := setupService(members, wsMap, false, nil, nil)
	a, _ := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", json.RawMessage(`{"text":"Proposal ready"}`))
	// remove membership before confirm
	svc.roles = &fakeMembership{members: map[string]bool{}}
	_, err := svc.ConfirmAction(context.Background(), a.ID, actor)
	if err != ErrNotMember {
		t.Fatalf("want ErrNotMember got %v", err)
	}
	// ensure still pending
	got, _ := repo.Get(context.Background(), a.ID)
	if got.Status == StatusApproved {
		t.Fatal("should not be approved after failed membership")
	}
}

func TestExecuteActionRequiresApproved(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Name: "org"}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	svc, _, _ := setupService(members, wsMap, false, nil, nil)
	svc.RegisterExecutor("slack", &fakeExecutor{supports: true})
	a, _ := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", json.RawMessage(`{"text":"Proposal ready"}`))
	_, _, err := svc.ExecuteAction(context.Background(), a.ID, actor, nil)
	if err != ErrNotApproved {
		t.Fatalf("want ErrNotApproved got %v", err)
	}
}

func TestE2ECommitmentProposalToSlack(t *testing.T) {
	// Commitment "I'll send you the proposal tomorrow" resurfaced → ladder 2 Prepare → workflow suspend → approve → ExecuteAction succeeds with audit
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Name: "Acme Org"}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	audit := &fakeAudit{}
	wf := &fakeWorkflow{}
	svc, _, _ := setupService(members, wsMap, false, audit, wf)
	// register mocked slack executor
	svc.RegisterExecutor("slack", &fakeExecutor{supports: true, result: json.RawMessage(`{"ok":true,"ts":"123","channel":"#general"}`)})
	// Request: commitment resurface payload
	payload := json.RawMessage(`{"text":"Proposal ready","channel":"#general"}`)
	a, err := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", payload)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if a.Status != StatusPending && a.Status != StatusRequiresApproval {
		t.Fatalf("want pending/requires_approval got %s", a.Status)
	}
	// Confirm by same actor
	approved, err := svc.ConfirmAction(context.Background(), a.ID, actor)
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if approved.Status != StatusApproved {
		t.Fatalf("want approved got %s", approved.Status)
	}
	// Execute
	executed, result, err := svc.ExecuteAction(context.Background(), a.ID, actor, nil)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if executed.Status != StatusExecuted {
		t.Fatalf("want executed got %s", executed.Status)
	}
	if string(result) == "" || !contains(string(result), "ok") {
		t.Fatalf("result missing ok: %s", string(result))
	}
	// audit trail: requested, approved, executed
	acts := map[string]int{}
	for _, e := range audit.entries {
		acts[e.action]++
	}
	for _, want := range []string{"action.requested", "action.approved", "action.executed"} {
		if acts[want] == 0 {
			t.Fatalf("missing audit %s entries %+v", want, audit.entries)
		}
		if acts[want] != 1 {
			t.Fatalf("audit %s count %d want 1", want, acts[want])
		}
	}
}

// Leaving the workspace between approval and execution revokes the action.
func TestExecuteActionRequiresCurrentMembership(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Name: "org"}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	svc, _, _ := setupService(members, wsMap, false, nil, nil)
	svc.RegisterExecutor("slack", &fakeExecutor{supports: true})
	a, _ := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", json.RawMessage(`{"text":"hi"}`))
	_, _ = svc.ConfirmAction(context.Background(), a.ID, actor)
	delete(members, actor.String()+":"+orgID.String())
	if _, _, err := svc.ExecuteAction(context.Background(), a.ID, actor, nil); err == nil {
		t.Fatal("a removed member must not execute a previously approved action")
	}
}

func TestExecuteActionSensitivityDenied(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Name: "org"}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	audit := &fakeAudit{}
	svc, _, _ := setupService(members, wsMap, true, audit, nil)
	svc.RegisterExecutor("slack", &fakeExecutor{supports: true})
	payload := json.RawMessage(`{"text":"Proposal ready","sensitivity":"confidential"}`)
	a, _ := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", payload)
	_, _ = svc.ConfirmAction(context.Background(), a.ID, actor)
	_, _, err := svc.ExecuteAction(context.Background(), a.ID, actor, nil)
	if err == nil || !contains(err.Error(), "sensitivity") {
		t.Fatalf("want sensitivity denied got %v", err)
	}
}

func TestDenyAction(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	other := mustUUID()
	ws := workspace.Workspace{ID: orgID, Name: "org"}
	members := map[string]bool{
		actor.String() + ":" + orgID.String(): true,
		other.String() + ":" + orgID.String(): true,
	}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	audit := &fakeAudit{}
	svc, _, _ := setupService(members, wsMap, false, audit, nil)

	a, err := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", json.RawMessage(`{"text":"Action to deny"}`))
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}

	// Other actor cannot deny
	_, err = svc.DenyAction(context.Background(), a.ID, other)
	if err != ErrNotOwner {
		t.Fatalf("expected ErrNotOwner, got %v", err)
	}

	// Legitimate owner denies
	denied, err := svc.DenyAction(context.Background(), a.ID, actor)
	if err != nil {
		t.Fatalf("deny failed: %v", err)
	}
	if denied.Status != StatusDenied {
		t.Fatalf("expected StatusDenied, got %v", denied.Status)
	}

	// Already decided
	_, err = svc.DenyAction(context.Background(), a.ID, actor)
	if err != ErrAlreadyDecided {
		t.Fatalf("expected ErrAlreadyDecided, got %v", err)
	}
}

func contains(s, sub string) bool {
	if len(sub) == 0 {
		return true
	}
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// --- Phase 2: governed agents and approvals ---

type governed struct {
	svc                 *Service
	repo                *memRepo
	audit               *fakeAudit
	ap                  *approvals.Service
	exec                *fakeExecutor
	ws, launcher, admin uuid.UUID
	clock               time.Time
}

func newGoverned(t *testing.T) *governed {
	t.Helper()
	g := &governed{ws: mustUUID(), launcher: mustUUID(), admin: mustUUID(), clock: time.Date(2026, 9, 25, 9, 0, 0, 0, time.UTC)}
	ms := &fakeMembership{
		members: map[string]bool{g.launcher.String() + ":" + g.ws.String(): true, g.admin.String() + ":" + g.ws.String(): true},
		roles:   map[string]string{g.admin.String() + ":" + g.ws.String(): "admin"},
	}
	g.svc, g.repo, g.audit, g.ap = setupGoverned(ms, false, nil, nil)
	now := func() time.Time { return g.clock }
	g.svc.now = now
	g.ap.SetClock(now)
	g.exec = &fakeExecutor{supports: true, result: json.RawMessage(`{"ok":true}`)}
	g.svc.RegisterExecutor("slack", g.exec)
	g.svc.RegisterExecutor("gmail", &fakeGmail{})
	return g
}

type fakeGmail struct{ calls int }

func (f *fakeGmail) SupportsAction(a string) bool { return a == "email_send" }
func (f *fakeGmail) ExecuteAction(context.Context, uuid.UUID, uuid.UUID, string, json.RawMessage) (json.RawMessage, error) {
	f.calls++
	return json.RawMessage(`{"sent":true}`), nil
}

func (g *governed) propose(t *testing.T, preset, connector, action string, grants ...string) (*Action, error) {
	t.Helper()
	p, err := actionpolicy.Preset(preset)
	if err != nil {
		t.Fatal(err)
	}
	p.ToolGrants = grants
	return g.svc.ProposeAgentAction(context.Background(), AgentProposal{
		WorkspaceID: g.ws, LaunchedBy: g.launcher, AgentDefinitionID: uuid.New(), AgentVersion: 2, Policy: p,
		ConnectorKey: connector, ActionName: action, Payload: json.RawMessage(`{"channel":"#team","text":"Weekly summary"}`),
		Reason: "It's Friday and the summary is ready", Evidence: json.RawMessage(`[{"title":"Standup notes"}]`),
	})
}

func (g *governed) inbox(t *testing.T, user uuid.UUID, role string) []approvals.View {
	t.Helper()
	items, err := g.ap.List(context.Background(), g.ws, user, role, "")
	if err != nil {
		t.Fatal(err)
	}
	return items
}

// Acceptance: a Supervised agent's medium+ steps always create an approval;
// a different admin can approve; the approved step then executes and every
// execution audit event carries agent, user, policy decision and approval.
func TestSupervisedAgentActionWaitsThenRunsOnAdminApproval(t *testing.T) {
	g := newGoverned(t)
	a, err := g.propose(t, actionpolicy.PresetSupervised, "slack", "slack_post", "slack:slack_post")
	if err != nil {
		t.Fatal(err)
	}
	if a.Status != StatusRequiresApproval || a.ApprovalID == nil || a.RequestedByKind != "agent" {
		t.Fatalf("supervised medium step must wait: %+v", a)
	}
	if g.exec.calls != 0 {
		t.Fatal("nothing may run before approval")
	}
	items := g.inbox(t, g.admin, "admin")
	if len(items) != 1 || !items[0].CanDecide || string(items[0].Evidence) == "[]" || items[0].Reason == "" {
		t.Fatalf("admin inbox = %+v", items)
	}

	res, err := g.ap.Decide(context.Background(), g.ws, *a.ApprovalID, g.admin, "admin", true, "")
	if err != nil || res.SubjectError != "" {
		t.Fatalf("decide: %v / %s", err, res.SubjectError)
	}
	got, _ := g.repo.Get(context.Background(), a.ID)
	if got.Status != StatusExecuted || g.exec.calls != 1 {
		t.Fatalf("approved agent step should have run: status %s calls %d", got.Status, g.exec.calls)
	}
	ev := g.audit.last("action.executed", "success")
	if ev == nil {
		t.Fatal("no execution audit event")
	}
	for _, k := range []string{"agent_id", "approval_id", "policy_decision", "approved_by", "requested_by"} {
		if ev.details[k] == nil {
			t.Fatalf("execution audit missing %s: %+v", k, ev.details)
		}
	}
	if ev.actorID != g.launcher {
		t.Fatal("the agent acts as the person who launched it")
	}
}

func TestMemberCantSignOffTheirAgentsHighRiskStep(t *testing.T) {
	g := newGoverned(t)
	a, err := g.propose(t, actionpolicy.PresetSupervised, "gmail", "email_send", "gmail:email_send")
	if err != nil {
		t.Fatal(err)
	}
	if a.Risk != "high" {
		t.Fatalf("external email is high risk, got %s", a.Risk)
	}
	if mine := g.inbox(t, g.launcher, "member"); len(mine) != 1 || mine[0].CanDecide {
		t.Fatal("the member sees the approval but can't decide it")
	}
	if _, err := g.svc.ConfirmAction(context.Background(), a.ID, g.launcher); err == nil {
		t.Fatal("confirming through /actions must not bypass the approver roles")
	}
	if _, err := g.ap.Decide(context.Background(), g.ws, *a.ApprovalID, g.admin, "admin", true, ""); err != nil {
		t.Fatal(err)
	}
}

func TestTrustedAgentRunsMediumStepsDirectly(t *testing.T) {
	g := newGoverned(t)
	a, err := g.propose(t, actionpolicy.PresetTrusted, "slack", "slack_post", "slack:slack_post")
	if err != nil {
		t.Fatal(err)
	}
	if a.Status != StatusExecuted || a.ApprovalID != nil || g.exec.calls != 1 {
		t.Fatalf("trusted medium step should run without approval: %+v calls=%d", a, g.exec.calls)
	}
}

func TestAgentWithoutGrantIsDeniedAndRecorded(t *testing.T) {
	g := newGoverned(t)
	a, err := g.propose(t, actionpolicy.PresetSupervised, "slack", "slack_post" /* no grants */)
	if !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("err = %v, want ErrPolicyDenied", err)
	}
	if a == nil || a.Status != StatusDenied {
		t.Fatal("a denied proposal is still recorded for the audit trail")
	}
	if g.audit.last("action.requested", "denied") == nil || g.exec.calls != 0 {
		t.Fatal("denial must be audited and nothing run")
	}
	if len(g.inbox(t, g.admin, "admin")) != 0 {
		t.Fatal("a denied step never reaches the inbox")
	}
}

func TestViewerCantLaunchActions(t *testing.T) {
	g := newGoverned(t)
	viewer := mustUUID()
	g.svc.roles = &fakeMembership{members: map[string]bool{viewer.String() + ":" + g.ws.String(): true}, roles: map[string]string{viewer.String() + ":" + g.ws.String(): "viewer"}}
	_, err := g.svc.RequestAction(context.Background(), workspace.Workspace{ID: g.ws}, viewer, nil, "slack", "slack_post", json.RawMessage(`{"text":"hi"}`))
	if !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("viewer request err = %v", err)
	}
}

// Acceptance: expired approvals can't execute.
func TestExpiredApprovalNeverRuns(t *testing.T) {
	g := newGoverned(t)
	a, _ := g.propose(t, actionpolicy.PresetSupervised, "slack", "slack_post", "slack:slack_post")
	g.clock = g.clock.Add(25 * time.Hour)
	if _, err := g.ap.Decide(context.Background(), g.ws, *a.ApprovalID, g.admin, "admin", true, ""); !errors.Is(err, approvals.ErrExpired) {
		t.Fatalf("err = %v, want expired", err)
	}
	got, _ := g.repo.Get(context.Background(), a.ID)
	if got.Status != StatusExpired || g.exec.calls != 0 {
		t.Fatalf("expired step: status %s, calls %d", got.Status, g.exec.calls)
	}
}

func TestPersonsApprovalLapsesBeforeExecution(t *testing.T) {
	g := newGoverned(t)
	a, _ := g.svc.RequestAction(context.Background(), workspace.Workspace{ID: g.ws}, g.launcher, nil, "slack", "slack_post", json.RawMessage(`{"text":"hi"}`))
	if _, err := g.svc.ConfirmAction(context.Background(), a.ID, g.launcher); err != nil {
		t.Fatal(err)
	}
	g.clock = g.clock.Add(25 * time.Hour)
	if _, _, err := g.svc.ExecuteAction(context.Background(), a.ID, g.launcher, nil); !errors.Is(err, ErrApprovalExpired) {
		t.Fatalf("err = %v, want ErrApprovalExpired", err)
	}
	got, _ := g.repo.Get(context.Background(), a.ID)
	if got.Status != StatusExpired || g.exec.calls != 0 {
		t.Fatal("a lapsed approval must not run")
	}
}

func TestSweeperExpiresWaitingAgentActions(t *testing.T) {
	g := newGoverned(t)
	a, _ := g.propose(t, actionpolicy.PresetSupervised, "slack", "slack_post", "slack:slack_post")
	g.clock = g.clock.Add(48 * time.Hour)
	if n, err := g.ap.ExpireDue(context.Background(), g.ws); err != nil || n != 1 {
		t.Fatalf("expired %d, %v", n, err)
	}
	got, _ := g.repo.Get(context.Background(), a.ID)
	if got.Status != StatusExpired {
		t.Fatalf("status %s", got.Status)
	}
}

func TestRejectionDeniesTheAction(t *testing.T) {
	g := newGoverned(t)
	a, _ := g.propose(t, actionpolicy.PresetSupervised, "slack", "slack_post", "slack:slack_post")
	if _, err := g.ap.Decide(context.Background(), g.ws, *a.ApprovalID, g.admin, "admin", false, "wrong channel"); err != nil {
		t.Fatal(err)
	}
	got, _ := g.repo.Get(context.Background(), a.ID)
	if got.Status != StatusDenied || g.exec.calls != 0 {
		t.Fatal("rejected step must be denied and not run")
	}
}

func TestSensitiveContentRaisesRisk(t *testing.T) {
	g := newGoverned(t)
	a, err := g.svc.RequestAction(context.Background(), workspace.Workspace{ID: g.ws}, g.launcher, nil, "slack", "slack_post", json.RawMessage(`{"text":"salaries","sensitivity":"confidential"}`))
	if err != nil {
		t.Fatal(err)
	}
	if a.Risk != "high" {
		t.Fatalf("confidential Slack post should be high risk, got %s", a.Risk)
	}
}
