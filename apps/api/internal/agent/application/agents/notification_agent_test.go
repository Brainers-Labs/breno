package agents

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"company-brain/api/internal/agent/domain"
	"company-brain/api/internal/application/notifications"
	"github.com/google/uuid"
)

// fakeScheduler records the last Schedule call, standing in for
// notifications.Service in tests.
type fakeScheduler struct {
	calls []scheduledCall
	err   error
}

type scheduledCall struct {
	orgID, userID  uuid.UUID
	title, message string
	dueAt          time.Time
}

func (f *fakeScheduler) Schedule(_ context.Context, orgID, userID uuid.UUID, title, message string, dueAt time.Time) (*notifications.ScheduledNotification, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.calls = append(f.calls, scheduledCall{orgID: orgID, userID: userID, title: title, message: message, dueAt: dueAt})
	return &notifications.ScheduledNotification{ID: uuid.New(), OrgID: orgID, UserID: userID, Title: title, Message: message, DueAt: dueAt, Status: "pending"}, nil
}

func TestNotificationAgent_ParsesAndSchedulesAReminder(t *testing.T) {
	provider := &fakeProvider{content: `{"title": "Vet appointment", "message": "Call the vet about the appointment.", "due_at": "2026-08-01T15:00:00Z"}`}
	scheduler := &fakeScheduler{}
	agent := NewNotificationAgent(&fakeResolver{provider: provider}, scheduler)

	orgID := uuid.New()
	userID := uuid.New()
	task := &domain.Task{ID: uuid.New(), OrgID: orgID, UserID: &userID, Goal: "remind me to call the vet on August 1st at 3pm"}
	result, err := agent.Execute(context.Background(), task)
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if result.Status != domain.StatusSucceeded {
		t.Fatalf("expected StatusSucceeded, got %s (err_msg=%s)", result.Status, result.ErrorMsg)
	}
	if len(scheduler.calls) != 1 {
		t.Fatalf("expected exactly 1 Schedule call, got %d", len(scheduler.calls))
	}
	call := scheduler.calls[0]
	if call.orgID != orgID || call.userID != userID {
		t.Errorf("expected org/user from the task, got orgID=%v userID=%v", call.orgID, call.userID)
	}
	if call.title != "Vet appointment" {
		t.Errorf("expected the extracted title, got %q", call.title)
	}
	wantDue, _ := time.Parse(time.RFC3339, "2026-08-01T15:00:00Z")
	if !call.dueAt.Equal(wantDue) {
		t.Errorf("expected due_at %v, got %v", wantDue, call.dueAt)
	}

	var out struct {
		Result string `json:"result"`
	}
	if err := json.Unmarshal(result.Outputs, &out); err != nil {
		t.Fatalf("unmarshal outputs: %v", err)
	}
	if out.Result == "" {
		t.Error("expected a non-empty confirmation result")
	}
}

func TestNotificationAgent_NoUserID_FailsCleanlyWithoutCallingTheModel(t *testing.T) {
	provider := &fakeProvider{content: `{"title": "T", "message": "M", "due_at": "2026-08-01T15:00:00Z"}`}
	scheduler := &fakeScheduler{}
	agent := NewNotificationAgent(&fakeResolver{provider: provider}, scheduler)

	task := &domain.Task{ID: uuid.New(), OrgID: uuid.New(), UserID: nil, Goal: "remind me tomorrow"}
	result, err := agent.Execute(context.Background(), task)
	if err != nil {
		t.Fatalf("Execute should return a Failed result, not a Go error: %v", err)
	}
	if result.Status != domain.StatusFailed {
		t.Fatalf("expected StatusFailed when the task has no submitting user, got %s", result.Status)
	}
	if provider.calls != 0 {
		t.Errorf("expected the LLM never to be called when there's no user to notify, got %d calls", provider.calls)
	}
	if len(scheduler.calls) != 0 {
		t.Errorf("expected nothing scheduled, got %d calls", len(scheduler.calls))
	}
}

func TestNotificationAgent_NoDateInGoal_FailsWithModelReportedError(t *testing.T) {
	provider := &fakeProvider{content: `{"error": "no date or time found in the goal"}`}
	scheduler := &fakeScheduler{}
	agent := NewNotificationAgent(&fakeResolver{provider: provider}, scheduler)

	userID := uuid.New()
	task := &domain.Task{ID: uuid.New(), OrgID: uuid.New(), UserID: &userID, Goal: "remind me about something someday"}
	result, err := agent.Execute(context.Background(), task)
	if err != nil {
		t.Fatalf("Execute should return a Failed result, not a Go error: %v", err)
	}
	if result.Status != domain.StatusFailed {
		t.Fatalf("expected StatusFailed when no date/time was found, got %s", result.Status)
	}
	if result.ErrorMsg != "no date or time found in the goal" {
		t.Errorf("expected the model's own error message surfaced, got %q", result.ErrorMsg)
	}
	if len(scheduler.calls) != 0 {
		t.Errorf("expected nothing scheduled, got %d calls", len(scheduler.calls))
	}
}

func TestNotificationAgent_UnparseableDueAt_FailsCleanly(t *testing.T) {
	provider := &fakeProvider{content: `{"title": "T", "message": "M", "due_at": "not a real timestamp"}`}
	scheduler := &fakeScheduler{}
	agent := NewNotificationAgent(&fakeResolver{provider: provider}, scheduler)

	userID := uuid.New()
	task := &domain.Task{ID: uuid.New(), OrgID: uuid.New(), UserID: &userID, Goal: "remind me sometime"}
	result, err := agent.Execute(context.Background(), task)
	if err != nil {
		t.Fatalf("Execute should return a Failed result, not a Go error: %v", err)
	}
	if result.Status != domain.StatusFailed {
		t.Fatalf("expected StatusFailed for an unparseable due_at, got %s", result.Status)
	}
	if len(scheduler.calls) != 0 {
		t.Errorf("expected nothing scheduled, got %d calls", len(scheduler.calls))
	}
}

func TestNotificationAgent_SchedulerError_FailsCleanly(t *testing.T) {
	provider := &fakeProvider{content: `{"title": "T", "message": "M", "due_at": "2026-08-01T15:00:00Z"}`}
	scheduler := &fakeScheduler{err: context.DeadlineExceeded}
	agent := NewNotificationAgent(&fakeResolver{provider: provider}, scheduler)

	userID := uuid.New()
	task := &domain.Task{ID: uuid.New(), OrgID: uuid.New(), UserID: &userID, Goal: "remind me tomorrow at 9am"}
	result, err := agent.Execute(context.Background(), task)
	if err != nil {
		t.Fatalf("Execute should return a Failed result, not a Go error: %v", err)
	}
	if result.Status != domain.StatusFailed {
		t.Fatalf("expected StatusFailed when the scheduler errors, got %s", result.Status)
	}
}
