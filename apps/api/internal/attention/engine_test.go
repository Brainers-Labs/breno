package attention

import (
	"context"
	"errors"
	"testing"

	"company-brain/api/internal/workspace"

	"github.com/google/uuid"
)

// mockMembership implements MembershipChecker.
type mockMembership struct {
	members map[uuid.UUID]map[uuid.UUID]bool
	err     error
}

func (m *mockMembership) IsMember(_ context.Context, userID, workspaceID uuid.UUID) (bool, error) {
	if m.err != nil {
		return false, m.err
	}
	if m.members == nil {
		return true, nil
	}
	if wsMap, ok := m.members[workspaceID]; ok {
		return wsMap[userID], nil
	}
	return false, nil
}

type mockNotification struct {
	calls int
	lastTitle string
}

func (m *mockNotification) Schedule(_ context.Context, _, _ uuid.UUID, title, _ string) error {
	m.calls++
	m.lastTitle = title
	return nil
}

type mockWorkflow struct {
	calls int
	lastLevel LadderLevel
	err error
}

func (m *mockWorkflow) RequestApproval(_ context.Context, _, _ uuid.UUID, _ CapturedEvent, d AutonomyDecision) error {
	m.calls++
	m.lastLevel = d.Level
	return m.err
}

func newEngineWithMocks() (*Engine, *mockMembership, *mockNotification, *mockWorkflow) {
	mem := &mockMembership{}
	notif := &mockNotification{}
	wf := &mockWorkflow{}
	eng := NewEngine(NewRuleScorer(), mem, nil)
	eng.SetNotificationSink(notif)
	eng.SetWorkflowGate(wf)
	return eng, mem, notif, wf
}

// Negative isolation test: Personal capture event scored with org permissions must fail.
func TestEngine_WorkspaceBoundary_PersonalVsOrg(t *testing.T) {
	personalWS := workspace.Workspace{ID: uuid.New(), Name: "personal", Type: workspace.TypePersonal}
	orgWS := workspace.Workspace{ID: uuid.New(), Name: "org", Type: workspace.TypeOrganization}
	actor := uuid.New()

	mem := &mockMembership{
		members: map[uuid.UUID]map[uuid.UUID]bool{
			personalWS.ID: {actor: true},
			orgWS.ID:      {actor: true},
		},
	}
	eng := NewEngine(NewRuleScorer(), mem, nil)

	// Personal event
	personalEvent := CapturedEvent{
		ID: uuid.New(), WorkspaceID: personalWS.ID, ActorID: actor,
		Title: "personal note", Content: "remember my personal task todo",
	}

	// Attempt to evaluate personal event using org workspace → must fail
	_, err := eng.Evaluate(context.Background(), orgWS, actor, personalEvent)
	if !errors.Is(err, ErrWorkspaceBoundary) {
		t.Fatalf("expected workspace boundary error for personal event in org workspace, got %v", err)
	}

	// Org event evaluated with personal workspace → must fail
	orgEvent := CapturedEvent{
		ID: uuid.New(), WorkspaceID: orgWS.ID, ActorID: actor,
		Title: "org note", Content: "important org decision",
	}
	_, err = eng.Evaluate(context.Background(), personalWS, actor, orgEvent)
	if !errors.Is(err, ErrWorkspaceBoundary) {
		t.Fatalf("expected boundary error for org event in personal workspace, got %v", err)
	}

	// Correct pairing must succeed
	res, err := eng.Evaluate(context.Background(), personalWS, actor, personalEvent)
	if err != nil {
		t.Fatalf("correct pairing failed: %v", err)
	}
	if res == nil {
		t.Fatal("expected result")
	}
}

func TestEngine_NotMember(t *testing.T) {
	ws := workspace.Workspace{ID: uuid.New(), Type: workspace.TypePersonal}
	actor := uuid.New()
	mem := &mockMembership{members: map[uuid.UUID]map[uuid.UUID]bool{ws.ID: {actor: false}}}
	eng := NewEngine(NewRuleScorer(), mem, nil)
	event := CapturedEvent{ID: uuid.New(), WorkspaceID: ws.ID, ActorID: actor, Content: "todo task"}
	_, err := eng.Evaluate(context.Background(), ws, actor, event)
	if !errors.Is(err, ErrNotMember) {
		t.Fatalf("expected not-member error, got %v", err)
	}
}

func TestEngine_Routing_ObserveSuggestPrepare(t *testing.T) {
	ws := workspace.Workspace{ID: uuid.New(), Type: workspace.TypePersonal}
	actor := uuid.New()
	eng, _, notif, wf := newEngineWithMocks()
	// allow membership by default (nil members map → true)
	_ = wf

	cases := []struct {
		name       string
		content    string
		wantRouted string
		wantLevel  LadderLevel
		expectNotif int
		expectWF   int
	}{
		{"observe", "the weather is nice", "observe", LevelObserve, 0, 0},
		{"suggest", "important personal meeting about project", "suggest", LevelSuggest, 1, 0},
		{"prepare", "Todo please prepare proposal due tomorrow your task", "prepare", LevelPrepare, 0, 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			notif.calls = 0
			wf.calls = 0
			event := CapturedEvent{ID: uuid.New(), WorkspaceID: ws.ID, ActorID: actor, Title: tc.name, Content: tc.content}
			res, err := eng.Evaluate(context.Background(), ws, actor, event)
			if err != nil {
				t.Fatalf("Evaluate failed: %v", err)
			}
			if res.Routed != tc.wantRouted {
				t.Errorf("routed got %q want %q (level %d score %.2f)", res.Routed, tc.wantRouted, res.Decision.Level, res.Score.OverallScore)
			}
			if res.Decision.Level != tc.wantLevel {
				t.Errorf("level got %d want %d", res.Decision.Level, tc.wantLevel)
			}
			if notif.calls != tc.expectNotif {
				t.Errorf("notification calls got %d want %d", notif.calls, tc.expectNotif)
			}
			if wf.calls != tc.expectWF {
				t.Errorf("workflow calls got %d want %d", wf.calls, tc.expectWF)
			}
		})
	}
}

func TestEngine_Routing_AskApproval(t *testing.T) {
	ws := workspace.Workspace{ID: uuid.New(), Type: workspace.TypeOrganization}
	actor := uuid.New()
	eng, _, _, wf := newEngineWithMocks()
	event := CapturedEvent{
		ID: uuid.New(), WorkspaceID: ws.ID, ActorID: actor,
		Title: "urgent approval needed",
		Content: "Important urgent: please review and approve the critical budget proposal and send it asap",
	}
	res, err := eng.Evaluate(context.Background(), ws, actor, event)
	if err != nil {
		t.Fatalf("Evaluate failed: %v", err)
	}
	if res.Decision.Level != LevelAskApproval {
		t.Fatalf("expected level 3 ask approval, got %d score %.2f", res.Decision.Level, res.Score.OverallScore)
	}
	if res.Routed != "ask_approval" {
		t.Errorf("expected ask_approval routed, got %s", res.Routed)
	}
	if wf.calls != 1 {
		t.Errorf("expected workflow gate called once, got %d", wf.calls)
	}
}

func TestEngine_Integration_CaptureToRouted_EndToEnd(t *testing.T) {
	// Simulates capture → scored → routed 0-2 end-to-end via attention.Engine.Evaluate
	// with mocked workflow/membership, no DB.
	ws := workspace.Workspace{ID: uuid.New(), Name: "My Workspace", Type: workspace.TypePersonal}
	actor := uuid.New()
	eng, _, notif, wf := newEngineWithMocks()

	events := []CapturedEvent{
		{ID: uuid.New(), WorkspaceID: ws.ID, ActorID: actor, Title: "Weather", Content: "nice day today"},
		{ID: uuid.New(), WorkspaceID: ws.ID, ActorID: actor, Title: "Meeting notes", Content: "important personal meeting about strategy, worth remembering"},
		{ID: uuid.New(), WorkspaceID: ws.ID, ActorID: actor, Title: "Task", Content: "Todo please prepare proposal due tomorrow your task"},
	}
	wantRouted := []string{"observe", "suggest", "prepare"}

	for i, ev := range events {
		notif.calls = 0
		wf.calls = 0
		res, err := eng.Evaluate(context.Background(), ws, actor, ev)
		if err != nil {
			t.Fatalf("event %d Evaluate failed: %v", i, err)
		}
		if res.Routed != wantRouted[i] {
			t.Errorf("event %d routed %q want %q (level %d overall %.2f)", i, res.Routed, wantRouted[i], res.Decision.Level, res.Score.OverallScore)
		}
		// Verify decision requires approval flag consistent with level
		if res.Decision.RequiresApproval != (res.Decision.Level >= LevelPrepare) {
			t.Errorf("event %d RequiresApproval mismatch", i)
		}
	}
}

func TestEngine_EvaluateWithPrefs(t *testing.T) {
	ws := workspace.Workspace{ID: uuid.New(), Type: workspace.TypePersonal}
	actor := uuid.New()
	eng, _, _, _ := newEngineWithMocks()
	event := CapturedEvent{
		ID: uuid.New(), WorkspaceID: ws.ID, ActorID: actor,
		Title: "urgent", Content: "Important urgent please approve critical proposal asap",
	}
	res, err := eng.EvaluateWithPrefs(context.Background(), ws, actor, event, map[string]int{"max_level": 1})
	if err != nil {
		t.Fatalf("failed: %v", err)
	}
	if res.Decision.Level != LevelSuggest {
		t.Errorf("expected capped to suggest (1), got %d", res.Decision.Level)
	}
}

func TestEngine_MissingWorkspaceID(t *testing.T) {
	ws := workspace.Workspace{ID: uuid.New(), Type: workspace.TypePersonal}
	actor := uuid.New()
	eng, _, _, _ := newEngineWithMocks()
	event := CapturedEvent{ID: uuid.New(), ActorID: actor, Content: "hello"}
	_, err := eng.Evaluate(context.Background(), ws, actor, event)
	if err == nil {
		t.Fatal("expected error for missing workspace_id")
	}
}
