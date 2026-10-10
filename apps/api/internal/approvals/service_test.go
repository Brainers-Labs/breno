package approvals

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"company-brain/api/internal/governance/actionpolicy"

	"github.com/google/uuid"
)

type recorder struct {
	mu                          sync.Mutex
	approved, rejected, expired []uuid.UUID
	fail                        error
}

func (r *recorder) OnApproved(_ context.Context, a *Approval, _ uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.approved = append(r.approved, a.SubjectID)
	return r.fail
}
func (r *recorder) OnRejected(_ context.Context, a *Approval, _ uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rejected = append(r.rejected, a.SubjectID)
	return nil
}
func (r *recorder) OnExpired(_ context.Context, a *Approval) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expired = append(r.expired, a.SubjectID)
	return nil
}

type auditLog struct {
	mu     sync.Mutex
	events []string
}

func (l *auditLog) Write(_ context.Context, _ uuid.UUID, _ *uuid.UUID, act string, _ *Approval, outcome string, _ map[string]any) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, act+":"+outcome)
	return nil
}

type fixture struct {
	svc   *Service
	subj  *recorder
	audit *auditLog
	clock time.Time
	org   uuid.UUID
}

func newFixture() *fixture {
	f := &fixture{subj: &recorder{}, audit: &auditLog{}, clock: time.Date(2026, 9, 25, 9, 0, 0, 0, time.UTC), org: uuid.New()}
	f.svc = NewService(NewMemoryRepository(), f.audit, nil)
	f.svc.SetClock(func() time.Time { return f.clock })
	f.svc.Handle(SubjectAction, f.subj)
	return f
}

func agentDecision(t *testing.T, risk actionpolicy.Risk) actionpolicy.Decision {
	t.Helper()
	p, _ := actionpolicy.Preset(actionpolicy.PresetSupervised)
	p.ToolGrants = []string{"slack:slack_post", "gmail:email_send"}
	d := actionpolicy.Decide(actionpolicy.Input{Risk: risk, Requester: actionpolicy.Requester{Kind: actionpolicy.KindAgent, Role: "member"}, Agent: &p})
	if d.Outcome != actionpolicy.Approve {
		t.Fatalf("expected an approval decision, got %s", d.Outcome)
	}
	return d
}

func (f *fixture) request(t *testing.T, requester uuid.UUID, d actionpolicy.Decision) *Approval {
	t.Helper()
	agent := uuid.New()
	a, err := f.svc.Request(context.Background(), Request{
		OrgID: f.org, SubjectType: SubjectAction, SubjectID: uuid.New(), Title: "Slack · post",
		RequestedBy: &requester, RequestedByKind: actionpolicy.KindAgent, AgentDefinitionID: &agent,
		Payload: []byte(`{"channel":"#team"}`), Decision: d,
	})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestSupervisedAgentApprovalByAnotherAdmin(t *testing.T) {
	f := newFixture()
	requester, admin := uuid.New(), uuid.New()
	a := f.request(t, requester, agentDecision(t, actionpolicy.RiskHigh))

	if a.ExpiresAt.Sub(f.clock) != actionpolicy.DefaultTTL {
		t.Fatalf("expires in %v", a.ExpiresAt.Sub(f.clock))
	}
	// A member who launched the agent can't sign off a high-risk step…
	if _, err := f.svc.Decide(context.Background(), f.org, a.ID, requester, "member", true, ""); !errors.Is(err, ErrNotEligible) {
		t.Fatalf("requester decide err = %v", err)
	}
	// …a different admin can.
	res, err := f.svc.Decide(context.Background(), f.org, a.ID, admin, "admin", true, "looks right")
	if err != nil {
		t.Fatal(err)
	}
	if res.Approval.Status != StatusApproved || *res.Approval.DecidedBy != admin {
		t.Fatalf("approval = %+v", res.Approval)
	}
	if len(f.subj.approved) != 1 || f.subj.approved[0] != a.SubjectID {
		t.Fatal("the action was not released")
	}
	// Decisions are final.
	if _, err := f.svc.Decide(context.Background(), f.org, a.ID, admin, "admin", false, ""); !errors.Is(err, ErrNotPending) {
		t.Fatalf("second decision err = %v", err)
	}
}

func TestExpiredApprovalCanNeverRun(t *testing.T) {
	f := newFixture()
	requester := uuid.New()
	a := f.request(t, requester, agentDecision(t, actionpolicy.RiskMedium))

	f.clock = a.ExpiresAt.Add(time.Second)
	if _, err := f.svc.Decide(context.Background(), f.org, a.ID, requester, "owner", true, ""); !errors.Is(err, ErrExpired) {
		t.Fatalf("err = %v, want ErrExpired", err)
	}
	if len(f.subj.approved) != 0 {
		t.Fatal("an expired approval released its action")
	}
	if len(f.subj.expired) != 1 {
		t.Fatal("the subject was not told it expired")
	}
	got, _ := f.svc.Get(context.Background(), f.org, a.ID)
	if got.Status != StatusExpired {
		t.Fatalf("status = %s", got.Status)
	}
}

func TestSweeperExpiresLapsedApprovals(t *testing.T) {
	f := newFixture()
	a := f.request(t, uuid.New(), agentDecision(t, actionpolicy.RiskMedium))
	b := f.request(t, uuid.New(), agentDecision(t, actionpolicy.RiskMedium))
	_ = b
	f.clock = a.ExpiresAt.Add(time.Minute)
	n, err := f.svc.ExpireDue(context.Background(), f.org)
	if err != nil || n != 2 {
		t.Fatalf("expired %d, err %v", n, err)
	}
	if n, _ := f.svc.ExpireDue(context.Background(), f.org); n != 0 {
		t.Fatal("expiry must be idempotent")
	}
}

func TestOtherWorkspaceCannotSeeOrDecide(t *testing.T) {
	f := newFixture()
	a := f.request(t, uuid.New(), agentDecision(t, actionpolicy.RiskMedium))
	other := uuid.New()
	if _, err := f.svc.Decide(context.Background(), other, a.ID, uuid.New(), "owner", true, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-workspace decide err = %v", err)
	}
	items, _ := f.svc.List(context.Background(), other, uuid.New(), "owner", "")
	if len(items) != 0 {
		t.Fatal("cross-workspace list leaked")
	}
}

func TestInboxMarksWhatEachMemberCanDecide(t *testing.T) {
	f := newFixture()
	requester := uuid.New()
	f.request(t, requester, agentDecision(t, actionpolicy.RiskHigh))

	mine, _ := f.svc.List(context.Background(), f.org, requester, "member", "")
	admins, _ := f.svc.List(context.Background(), f.org, uuid.New(), "admin", "")
	viewers, _ := f.svc.List(context.Background(), f.org, uuid.New(), "viewer", "")
	if len(mine) != 1 || mine[0].CanDecide {
		t.Fatal("a member requester must see but not decide a high-risk approval")
	}
	if !admins[0].CanDecide || viewers[0].CanDecide {
		t.Fatal("eligibility flags wrong")
	}
	f.clock = f.clock.Add(48 * time.Hour)
	if open, _ := f.svc.List(context.Background(), f.org, requester, "admin", ""); len(open) != 0 {
		t.Fatal("expired approvals must leave the pending inbox")
	}
}

func TestRejectAndSubjectFailureAreReported(t *testing.T) {
	f := newFixture()
	requester := uuid.New()
	a := f.request(t, requester, agentDecision(t, actionpolicy.RiskMedium))
	if _, err := f.svc.Decide(context.Background(), f.org, a.ID, requester, "member", false, "not now"); err != nil {
		t.Fatal(err)
	}
	if len(f.subj.rejected) != 1 {
		t.Fatal("rejection not applied")
	}

	f.subj.fail = errors.New("slack: channel_not_found")
	b := f.request(t, requester, agentDecision(t, actionpolicy.RiskMedium))
	res, err := f.svc.Decide(context.Background(), f.org, b.ID, requester, "member", true, "")
	if err != nil || res.SubjectError == "" || res.Approval.Status != StatusApproved {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestRequestValidation(t *testing.T) {
	f := newFixture()
	allow := actionpolicy.Decision{Outcome: actionpolicy.Allow, Risk: actionpolicy.RiskLow}
	if _, err := f.svc.Request(context.Background(), Request{OrgID: f.org, SubjectType: SubjectAction, SubjectID: uuid.New(), Title: "x", Decision: allow}); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("an allowed step must not open an approval")
	}
	orphan := actionpolicy.Decision{Outcome: actionpolicy.Approve, Risk: actionpolicy.RiskMedium, RequesterMayApprove: true}
	if _, err := f.svc.Request(context.Background(), Request{OrgID: f.org, SubjectType: SubjectAction, SubjectID: uuid.New(), Title: "x", Decision: orphan}); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("an approval nobody can decide must be refused")
	}
}

func TestAuditTrail(t *testing.T) {
	f := newFixture()
	requester := uuid.New()
	a := f.request(t, requester, agentDecision(t, actionpolicy.RiskHigh))
	_, _ = f.svc.Decide(context.Background(), f.org, a.ID, requester, "member", true, "")
	_, _ = f.svc.Decide(context.Background(), f.org, a.ID, uuid.New(), "owner", true, "")
	want := []string{"approval.requested:success", "approval.approved:denied", "approval.approved:success"}
	if len(f.audit.events) != len(want) {
		t.Fatalf("events = %v", f.audit.events)
	}
	for i := range want {
		if f.audit.events[i] != want[i] {
			t.Fatalf("events = %v", f.audit.events)
		}
	}
}
