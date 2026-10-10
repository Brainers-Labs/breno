package application

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"company-brain/api/internal/agent/domain"
	"company-brain/api/internal/approvals"
	memoryApp "company-brain/api/internal/intelligence/memory/application"

	"github.com/google/uuid"
)

type gateFixture struct {
	repo   *MockRepo
	engine *WorkflowEngine
	ap     *approvals.Service
	run    *domain.WorkflowRun
	step   *domain.WorkflowStep
	clock  time.Time
}

func newGate(t *testing.T, input string) *gateFixture {
	t.Helper()
	f := &gateFixture{repo: NewMockRepo(), clock: time.Date(2026, 9, 25, 9, 0, 0, 0, time.UTC)}
	memEngine := memoryApp.NewMemoryEngine(&MockMemoryRepo{}, nil, memoryApp.NewEventBus(), 30.0)
	f.engine = NewWorkflowEngine(f.repo, NewAgentRegistry(), memEngine)
	f.ap = approvals.NewService(approvals.NewMemoryRepository(), nil, nil)
	f.ap.SetClock(func() time.Time { return f.clock })
	f.engine.SetApprovals(f.ap)
	f.ap.Handle(approvals.SubjectWorkflowStep, f.engine)

	f.run = &domain.WorkflowRun{ID: uuid.New(), OrgID: uuid.New(), Status: domain.RunRunning,
		Context: json.RawMessage(`{"draft_text":"Weekly digest ready"}`), CreatedAt: f.clock}
	_ = f.repo.SaveRun(context.Background(), f.run)
	f.step = &domain.WorkflowStep{ID: uuid.New(), RunID: f.run.ID, NodeID: "approve", AgentName: "HumanApproval",
		Goal: "Publish the weekly digest", Status: domain.StepPending, RuntimeInput: json.RawMessage(input)}
	_ = f.repo.SaveStep(context.Background(), f.step)
	f.engine.executeStep(f.run.ID, f.step.ID)
	return f
}

func (f *gateFixture) current(t *testing.T) *domain.WorkflowStep {
	t.Helper()
	s, err := f.repo.GetStep(context.Background(), f.step.ID)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestHumanApprovalGateOpensAnApproval(t *testing.T) {
	f := newGate(t, `{"approver_roles":["owner"],"risk":"high","approval_ttl_minutes":60}`)
	s := f.current(t)
	if s.Status != domain.StepSuspended || s.ApprovalID == nil {
		t.Fatalf("gate should suspend and file an approval: %+v", s)
	}
	ap, err := f.ap.Get(context.Background(), f.run.OrgID, *s.ApprovalID)
	if err != nil {
		t.Fatal(err)
	}
	if ap.Risk != "high" || len(ap.ApproverRoles) != 1 || ap.ApproverRoles[0] != "owner" || ap.ExpiresAt.Sub(f.clock) != time.Hour {
		t.Fatalf("gate config not honored: %+v", ap)
	}
	if ap.Title != "Publish the weekly digest" || len(ap.Payload) == 0 {
		t.Fatal("the approver must see what the step is about")
	}
}

func TestGateDecisionsAreScopedAndRoleChecked(t *testing.T) {
	f := newGate(t, `{}`)
	ctx := context.Background()
	if _, err := f.engine.DecideStep(ctx, uuid.New(), f.step.ID, uuid.New(), "owner", true, ""); !errors.Is(err, ErrStepNotFound) {
		t.Fatalf("another workspace must not see the step: %v", err)
	}
	if _, err := f.engine.DecideStep(ctx, f.run.OrgID, f.step.ID, uuid.New(), "member", true, ""); !errors.Is(err, approvals.ErrNotEligible) {
		t.Fatalf("a member is not a default approver: %v", err)
	}
	approver := uuid.New()
	res, err := f.engine.DecideStep(ctx, f.run.OrgID, f.step.ID, approver, "admin", true, "")
	if err != nil || res.SubjectError != "" {
		t.Fatalf("admin approval: %v %v", err, res)
	}
	s := f.current(t)
	if s.Status != domain.StepSucceeded {
		t.Fatalf("approved gate should succeed, got %s", s.Status)
	}
	var out map[string]any
	_ = json.Unmarshal(s.RuntimeOutput, &out)
	if out["approver"] != approver.String() || out["approval_id"] == nil {
		t.Fatalf("the step must record who approved: %s", s.RuntimeOutput)
	}
}

func TestRejectedGateFailsTheStep(t *testing.T) {
	f := newGate(t, `{}`)
	if _, err := f.engine.DecideStep(context.Background(), f.run.OrgID, f.step.ID, uuid.New(), "owner", false, "numbers are wrong"); err != nil {
		t.Fatal(err)
	}
	s := f.current(t)
	if s.Status != domain.StepFailed || s.ErrorMsg != "rejected by approver: numbers are wrong" {
		t.Fatalf("step = %s %q", s.Status, s.ErrorMsg)
	}
}

func TestExpiredGateFailsTheStep(t *testing.T) {
	f := newGate(t, `{"approval_ttl_minutes":30}`)
	f.clock = f.clock.Add(31 * time.Minute)
	if n, err := f.ap.ExpireDue(context.Background(), f.run.OrgID); err != nil || n != 1 {
		t.Fatalf("expired %d %v", n, err)
	}
	s := f.current(t)
	if s.Status != domain.StepFailed {
		t.Fatalf("expired gate should fail the step, got %s", s.Status)
	}
	if _, err := f.engine.DecideStep(context.Background(), f.run.OrgID, f.step.ID, uuid.New(), "owner", true, ""); !errors.Is(err, ErrStepNotSuspended) {
		t.Fatalf("an expired gate can't be approved: %v", err)
	}
}
