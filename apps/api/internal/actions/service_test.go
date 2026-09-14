package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"company-brain/api/internal/attention"
	"company-brain/api/internal/workspace"
	"github.com/google/uuid"
)

// fakes

type fakeMembership struct {
	members map[string]bool
}

func (f *fakeMembership) IsMember(_ context.Context, userID, workspaceID uuid.UUID) (bool, error) {
	k := userID.String() + ":" + workspaceID.String()
	return f.members[k], nil
}

type fakeWorkspaceReader struct {
	workspaces map[uuid.UUID]workspace.Workspace
}

func (f *fakeWorkspaceReader) Get(_ context.Context, id uuid.UUID) (*workspace.Workspace, error) {
	ws, ok := f.workspaces[id]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	return &ws, nil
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
	wsID, actorID uuid.UUID
	action, resourceID, outcome string
}

func (f *fakeAudit) WriteAudit(_ context.Context, wsID, actorID uuid.UUID, act, resourceID, outcome string) error {
	f.entries = append(f.entries, auditEntry{wsID, actorID, act, resourceID, outcome})
	return nil
}

type fakeWorkflow struct {
	called int
}

func (f *fakeWorkflow) RequestApproval(_ context.Context, _, _ uuid.UUID, _ attention.CapturedEvent, _ attention.AutonomyDecision) error {
	f.called++
	return nil
}

type fakeExecutor struct {
	supports bool
	result   json.RawMessage
	err      error
}

func (f *fakeExecutor) SupportsAction(action string) bool { return f.supports && action == "slack_post" }
func (f *fakeExecutor) ExecuteAction(_ context.Context, _, _ uuid.UUID, action string, payload json.RawMessage) (json.RawMessage, error) {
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

func setupService(members map[string]bool, wsMap map[uuid.UUID]workspace.Workspace, labelDeny bool, audit *fakeAudit, wf *fakeWorkflow) (*Service, *memRepo, *fakeAudit) {
	repo := newMemRepo()
	ms := &fakeMembership{members: members}
	wsReader := &fakeWorkspaceReader{workspaces: wsMap}
	lf := &fakeLabelEnforcer{deny: labelDeny}
	if audit == nil {
		audit = &fakeAudit{}
	}
	var gate WorkflowGate
	if wf != nil {
		gate = wf
	}
	svc := NewService(repo, ms, wsReader, lf, audit, gate, attention.NewRuleScorer(), nil)
	return svc, repo, audit
}

func TestSupportsActionViaService(t *testing.T) {
	if !SupportsAction(workspace.TypeOrganization, "slack", "slack_post") {
		t.Fatal("org slack should be supported")
	}
	if SupportsAction(workspace.TypePersonal, "slack", "slack_post") {
		t.Fatal("personal slack should not be supported")
	}
}

func TestRequestActionPersonalSlackDenied(t *testing.T) {
	personalID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: personalID, Type: workspace.TypePersonal, Name: "personal"}
	members := map[string]bool{actor.String() + ":" + personalID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{personalID: ws}
	svc, _, audit := setupService(members, wsMap, false, nil, nil)
	_, err := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", json.RawMessage(`{"text":"Proposal ready"}`))
	if err != ErrToolNotAllowedForWorkspace {
		t.Fatalf("want ErrToolNotAllowed got %v", err)
	}
	if len(audit.entries) != 1 || audit.entries[0].outcome != "denied" {
		t.Fatalf("audit denied missing %+v", audit.entries)
	}
}

func TestRequestActionOrgSlackSuccess(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Type: workspace.TypeOrganization, Name: "org"}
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
	// ladder level is derived via scorer; payload with slack_post actionable may be 1-2, check not 4-5
	if a.LadderLevel < 0 || a.LadderLevel > 3 {
		t.Fatalf("ladder %d out of 0-3", a.LadderLevel)
	}
	// high urgency payload should trigger workflow gate when level >=2
	highPayload := json.RawMessage(`{"text":"URGENT please send proposal deadline tomorrow asap action required for Acme investor meeting"}`)
	a2, _ := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", highPayload)
	if a2.LadderLevel >= 2 && wf.called == 0 {
		t.Fatalf("expected workflow gate for high score level %d", a2.LadderLevel)
	}
}

func TestRequestActionLadderMapping(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Type: workspace.TypeOrganization, Name: "org"}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	svc, _, _ := setupService(members, wsMap, false, nil, nil)
	cases := []struct {
		name    string
		payload string
		minLevel, maxLevel int
	}{
		{"observe low signal", `{"text":"FYI no action needed" }`, 0, 1},
		{"suggest moderate", `{"text":"you might want to review the proposal" }`, 0, 2},
		{"prepare actionable", `{"text":"please draft proposal for Acme deadline tomorrow" }`, 1, 3},
		{"ask approval urgent", `{"text":"URGENT send proposal asap deadline tomorrow action required important" }`, 2, 3},
	}
	for _, tc := range cases {
		a, err := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", json.RawMessage(tc.payload))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if a.LadderLevel < tc.minLevel || a.LadderLevel > tc.maxLevel {
			t.Fatalf("%s ladder %d not in [%d,%d]", tc.name, a.LadderLevel, tc.minLevel, tc.maxLevel)
		}
	}
}

func TestConfirmActionSameActorCheck(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	other := mustUUID()
	ws := workspace.Workspace{ID: orgID, Type: workspace.TypeOrganization, Name: "org"}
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
	ws := workspace.Workspace{ID: orgID, Type: workspace.TypeOrganization, Name: "org"}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	svc, repo, _ := setupService(members, wsMap, false, nil, nil)
	a, _ := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", json.RawMessage(`{"text":"Proposal ready"}`))
	// remove membership before confirm
	svc.membership = &fakeMembership{members: map[string]bool{}}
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
	ws := workspace.Workspace{ID: orgID, Type: workspace.TypeOrganization, Name: "org"}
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
	ws := workspace.Workspace{ID: orgID, Type: workspace.TypeOrganization, Name: "Acme Org"}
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
	// personal attempt denied isolation
	personalID := mustUUID()
	personalWS := workspace.Workspace{ID: personalID, Type: workspace.TypePersonal, Name: "personal"}
	personalMembers := map[string]bool{actor.String() + ":" + personalID.String(): true}
	personalWSMap := map[uuid.UUID]workspace.Workspace{personalID: personalWS}
	svc2, _, audit2 := setupService(personalMembers, personalWSMap, false, nil, nil)
	_, err = svc2.RequestAction(context.Background(), personalWS, actor, nil, "slack", "slack_post", payload)
	if err != ErrToolNotAllowedForWorkspace {
		t.Fatalf("personal slack_post should be denied, got %v", err)
	}
	if len(audit2.entries) == 0 || audit2.entries[0].outcome != "denied" {
		t.Fatalf("personal denied audit missing %+v", audit2.entries)
	}
}

func TestExecuteActionWorkspaceBoundaryEnforced(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Type: workspace.TypeOrganization, Name: "org"}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	svc, _, _ := setupService(members, wsMap, false, nil, nil)
	svc.RegisterExecutor("slack", &fakeExecutor{supports: true})
	a, _ := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", json.RawMessage(`{"text":"hi"}`))
	_, _ = svc.ConfirmAction(context.Background(), a.ID, actor)
	// Simulate workspace type change to personal after confirm — should deny on execute via allow-list
	svc.workspaceRead = &fakeWorkspaceReader{workspaces: map[uuid.UUID]workspace.Workspace{orgID: {ID: orgID, Type: workspace.TypePersonal}}}
	_, _, err := svc.ExecuteAction(context.Background(), a.ID, actor, nil)
	if err != ErrToolNotAllowedForWorkspace {
		t.Fatalf("want tool_not_allowed on execute after type mismatch got %v", err)
	}
}

func TestExecuteActionSensitivityDenied(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Type: workspace.TypeOrganization, Name: "org"}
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
	ws := workspace.Workspace{ID: orgID, Type: workspace.TypeOrganization, Name: "org"}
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

func TestRequestActionWithPrefsCap(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Type: workspace.TypeOrganization, Name: "org"}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	svc, _, _ := setupService(members, wsMap, false, nil, nil)

	// High priority payload that would normally be level 3
	payload := json.RawMessage(`{"text":"URGENT send proposal asap deadline tomorrow action required important"}`)

	// Cap at max_level 1
	a1, err := svc.RequestActionWithPrefs(context.Background(), ws, actor, nil, "slack", "slack_post", payload, map[string]int{"max_level": 1})
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if a1.LadderLevel > 1 {
		t.Fatalf("expected ladder <= 1, got %d", a1.LadderLevel)
	}
	if a1.Status != StatusPending {
		t.Fatalf("expected StatusPending for level <= 1, got %s", a1.Status)
	}

	// Without cap, level >= 2 -> StatusRequiresApproval
	a2, err := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", payload)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if a2.LadderLevel >= 2 && a2.Status != StatusRequiresApproval {
		t.Fatalf("expected StatusRequiresApproval for level >= 2, got %s", a2.Status)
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
