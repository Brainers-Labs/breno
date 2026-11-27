package harness

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func newTestRun(t *testing.T) (*FakeAdapter, *MemoryStore, *Session) {
	t.Helper()
	store := NewMemoryStore()
	adapter := NewFakeAdapter(store)
	s, err := adapter.Start(context.Background(), StartRequest{
		OrgID:          uuid.New(),
		Harness:        "opencode",
		HarnessVersion: "test",
		Task:           "Open a pull request for the failing test",
		BudgetCoins:    10,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	return adapter, store, s
}

func TestSessionTransitions(t *testing.T) {
	valid := []struct{ from, to Status }{
		{StatusQueued, StatusRunning},
		{StatusQueued, StatusCancelled},
		{StatusRunning, StatusWaitingApproval},
		{StatusRunning, StatusCompleted},
		{StatusWaitingApproval, StatusRunning},
		{StatusWaitingApproval, StatusCompleted},
		{StatusWaitingApproval, StatusCancelled},
	}
	for _, tc := range valid {
		if !CanTransition(tc.from, tc.to) {
			t.Errorf("expected %s -> %s to be valid", tc.from, tc.to)
		}
	}
	invalid := []struct{ from, to Status }{
		{StatusCompleted, StatusRunning},
		{StatusCancelled, StatusRunning},
		{StatusFailed, StatusQueued},
		{StatusQueued, StatusCompleted},
	}
	for _, tc := range invalid {
		if CanTransition(tc.from, tc.to) {
			t.Errorf("expected %s -> %s to be invalid", tc.from, tc.to)
		}
	}
}

func TestFakeAdapterApprovalResumeNoDuplicateWrite(t *testing.T) {
	_, store, s := newTestRun(t)
	ctx := context.Background()

	if s.Status != StatusWaitingApproval {
		t.Fatalf("status = %s, want waiting_approval", s.Status)
	}
	before, err := store.Events(ctx, s.OrgID, s.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := countToolStart(before, "github.open_pr"); got != 0 {
		t.Fatalf("write started before approval: %d", got)
	}

	// A new adapter simulates a process restart; the store is the only state.
	restarted := NewFakeAdapter(store)
	if err := restarted.Decide(ctx, s.OrgID, s.ID, uuid.New(), true, "looks good"); err != nil {
		t.Fatalf("decide: %v", err)
	}
	got, err := store.GetSession(ctx, s.OrgID, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusCompleted {
		t.Fatalf("status = %s, want completed", got.Status)
	}

	events, err := store.Events(ctx, s.OrgID, s.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if n := countToolStart(events, "github.open_pr"); n != 1 {
		t.Fatalf("write started %d times, want exactly 1", n)
	}
	assertIncreasingSeq(t, events)

	if err := restarted.Decide(ctx, s.OrgID, s.ID, uuid.New(), true, "again"); !errors.Is(err, ErrTerminal) {
		t.Fatalf("second decision err = %v, want ErrTerminal", err)
	}
}

func TestFakeAdapterRejectDoesNotWrite(t *testing.T) {
	adapter, store, s := newTestRun(t)
	ctx := context.Background()

	if err := adapter.Decide(ctx, s.OrgID, s.ID, uuid.New(), false, "not now"); err != nil {
		t.Fatalf("decide: %v", err)
	}
	got, err := store.GetSession(ctx, s.OrgID, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusCompleted {
		t.Fatalf("status = %s, want completed", got.Status)
	}
	events, err := store.Events(ctx, s.OrgID, s.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if n := countToolStart(events, "github.open_pr"); n != 0 {
		t.Fatalf("write started after rejection: %d", n)
	}
}

func TestFakeAdapterCancel(t *testing.T) {
	adapter, store, s := newTestRun(t)
	ctx := context.Background()

	if err := adapter.Cancel(ctx, s.OrgID, s.ID); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	got, err := store.GetSession(ctx, s.OrgID, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusCancelled {
		t.Fatalf("status = %s, want cancelled", got.Status)
	}
	if err := adapter.Decide(ctx, s.OrgID, s.ID, uuid.New(), true, ""); !errors.Is(err, ErrTerminal) {
		t.Fatalf("decide after cancel err = %v, want ErrTerminal", err)
	}
}

func TestMemoryStoreScopesByOrg(t *testing.T) {
	_, store, s := newTestRun(t)
	ctx := context.Background()

	if _, err := store.GetSession(ctx, uuid.New(), s.ID); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("cross-org get err = %v, want ErrSessionNotFound", err)
	}
	if _, err := store.Events(ctx, uuid.New(), s.ID, 0); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("cross-org events err = %v, want ErrSessionNotFound", err)
	}
}

func TestStartRequestValidation(t *testing.T) {
	org := uuid.New()
	cases := []struct {
		name string
		req  StartRequest
	}{
		{"missing org", StartRequest{Harness: "opencode", Task: "x"}},
		{"missing harness", StartRequest{OrgID: org, Task: "x"}},
		{"missing task", StartRequest{OrgID: org, Harness: "opencode"}},
		{"negative budget", StartRequest{OrgID: org, Harness: "opencode", Task: "x", BudgetCoins: -1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.req.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func countToolStart(events []Event, tool string) int {
	n := 0
	for _, ev := range events {
		if ev.Type != EventToolStarted {
			continue
		}
		var p struct {
			Tool string `json:"tool"`
		}
		if json.Unmarshal(ev.Payload, &p) == nil && p.Tool == tool {
			n++
		}
	}
	return n
}

func assertIncreasingSeq(t *testing.T, events []Event) {
	t.Helper()
	var last int64
	for _, ev := range events {
		if ev.Seq <= last {
			t.Fatalf("event seq %d after %d", ev.Seq, last)
		}
		last = ev.Seq
	}
}
