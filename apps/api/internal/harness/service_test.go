package harness

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"company-brain/api/internal/approvals"
	"company-brain/api/internal/governance/actionpolicy"

	"github.com/google/uuid"
)

type fakeQueue struct{ resumes int }

func (f *fakeQueue) EnqueueResume(context.Context, uuid.UUID, uuid.UUID) error {
	f.resumes++
	return nil
}

func newServiceRun(t *testing.T) (*Service, *MemoryStore, *approvals.Service, *fakeQueue, *Session, uuid.UUID) {
	t.Helper()
	org, user := uuid.New(), uuid.New()
	store := NewMemoryStore()
	s := &Session{
		ID: uuid.New(), OrgID: org, CreatedBy: &user,
		Harness: "opencode", HarnessVersion: "test", Status: StatusRunning,
		Task: "Open a pull request", Context: json.RawMessage(`{}`),
		CreatedAt: time.Now().UTC(),
	}
	if err := store.CreateSession(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	approvalSvc := approvals.NewService(approvals.NewMemoryRepository(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	q := &fakeQueue{}
	svc := NewService(store, approvalSvc, q, slog.New(slog.NewTextHandler(io.Discard, nil)))
	approvalSvc.Handle(approvals.SubjectHarnessSession, svc)
	return svc, store, approvalSvc, q, s, user
}

func TestRequestApprovalPausesAndApprovalResumes(t *testing.T) {
	svc, store, approvalSvc, q, s, user := newServiceRun(t)
	ctx := context.Background()

	a, err := svc.RequestApproval(ctx, s.OrgID, ApprovalRequest{
		SessionID: s.ID, UserID: user, Title: "Open a PR", Reason: "code change",
		Risk:    actionpolicy.RiskMedium,
		Payload: json.RawMessage(`{"repo":"breno","branch":"agent/fix"}`),
	})
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if a.Status != approvals.StatusPending || a.SubjectType != approvals.SubjectHarnessSession {
		t.Fatalf("unexpected approval: %+v", a)
	}
	got, _ := store.GetSession(ctx, s.OrgID, s.ID)
	if got.Status != StatusWaitingApproval {
		t.Fatalf("session status = %s, want waiting_approval", got.Status)
	}

	res, err := approvalSvc.Decide(ctx, s.OrgID, a.ID, user, actionpolicy.RoleOwner, true, "looks good")
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if res.SubjectError != "" {
		t.Fatalf("subject error: %s", res.SubjectError)
	}
	got, _ = store.GetSession(ctx, s.OrgID, s.ID)
	if got.Status != StatusRunning {
		t.Fatalf("after approval status = %s, want running", got.Status)
	}
	if q.resumes != 1 {
		t.Fatalf("resume jobs = %d, want 1", q.resumes)
	}

	events, _ := store.Events(ctx, s.OrgID, s.ID, 0)
	if len(events) < 2 {
		t.Fatalf("events = %d, want requested + decided", len(events))
	}
}

func TestRejectApprovalCancelsSession(t *testing.T) {
	svc, store, approvalSvc, q, s, user := newServiceRun(t)
	ctx := context.Background()
	a, err := svc.RequestApproval(ctx, s.OrgID, ApprovalRequest{SessionID: s.ID, UserID: user, Risk: actionpolicy.RiskHigh})
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	res, err := approvalSvc.Decide(ctx, s.OrgID, a.ID, user, actionpolicy.RoleOwner, false, "no")
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if res.SubjectError != "" {
		t.Fatalf("subject error: %s", res.SubjectError)
	}
	got, _ := store.GetSession(ctx, s.OrgID, s.ID)
	if got.Status != StatusCancelled {
		t.Fatalf("status = %s, want cancelled", got.Status)
	}
	if q.resumes != 0 {
		t.Fatalf("resume jobs = %d, want 0", q.resumes)
	}
}

func TestRequestApprovalRequiresSessionOwner(t *testing.T) {
	svc, _, _, _, s, _ := newServiceRun(t)
	_, err := svc.RequestApproval(context.Background(), s.OrgID, ApprovalRequest{
		SessionID: s.ID, UserID: uuid.New(), Risk: actionpolicy.RiskMedium,
	})
	if !errors.Is(err, ErrNotSessionOwner) {
		t.Fatalf("err = %v, want ErrNotSessionOwner", err)
	}
}

func TestApprovalStatusScopesToOwner(t *testing.T) {
	svc, _, approvalSvc, _, s, user := newServiceRun(t)
	ctx := context.Background()
	a, err := svc.RequestApproval(ctx, s.OrgID, ApprovalRequest{SessionID: s.ID, UserID: user, Risk: actionpolicy.RiskLow})
	if err != nil {
		t.Fatal(err)
	}
	view, err := svc.ApprovalStatus(ctx, s.OrgID, user, a.ID)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if view.Status != string(approvals.StatusPending) || view.SessionState != string(StatusWaitingApproval) {
		t.Fatalf("unexpected view: %+v", view)
	}
	if _, err := svc.ApprovalStatus(ctx, s.OrgID, uuid.New(), a.ID); !errors.Is(err, ErrNotSessionOwner) {
		t.Fatalf("other user err = %v, want ErrNotSessionOwner", err)
	}
	_ = approvalSvc
}
