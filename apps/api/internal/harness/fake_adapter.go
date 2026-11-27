package harness

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// FakeAdapter is a deterministic adapter for contract tests and local
// development. It performs no model call and has no side effects outside the
// store; it exists to prove the session/approval/resume semantics.
type FakeAdapter struct {
	store Store
}

// NewFakeAdapter wires the fake to a store.
func NewFakeAdapter(store Store) *FakeAdapter {
	return &FakeAdapter{store: store}
}

// Start creates a session, emits a read step, and pauses on an approval.
func (a *FakeAdapter) Start(ctx context.Context, req StartRequest) (*Session, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	s := &Session{
		ID:              uuid.New(),
		OrgID:           req.OrgID,
		EmployeeID:      req.EmployeeID,
		EmployeeVersion: req.EmployeeVersion,
		CreatedBy:       req.CreatedBy,
		Harness:         req.Harness,
		HarnessVersion:  req.HarnessVersion,
		Status:          StatusQueued,
		Task:            req.Task,
		Context:         req.Context,
		ModelProvider:   req.ModelProvider,
		Model:           req.Model,
		BudgetCoins:     req.BudgetCoins,
		CreatedAt:       now,
	}
	if s.Context == nil {
		s.Context = json.RawMessage(`{}`)
	}
	if err := a.store.CreateSession(ctx, s); err != nil {
		return nil, err
	}
	if err := s.Transition(StatusRunning); err != nil {
		return nil, err
	}
	if err := a.store.UpdateSession(ctx, s); err != nil {
		return nil, err
	}
	if _, err := a.append(ctx, s, EventSessionStarted, map[string]any{
		"harness": s.Harness, "version": s.HarnessVersion, "task": s.Task,
	}); err != nil {
		return nil, err
	}
	if _, err := a.append(ctx, s, EventMessage, map[string]any{
		"role": "assistant", "text": "I will inspect the workspace, then open a pull request.",
	}); err != nil {
		return nil, err
	}
	if _, err := a.append(ctx, s, EventToolStarted, map[string]any{
		"tool": "breno.search", "risk": "low",
	}); err != nil {
		return nil, err
	}
	if _, err := a.append(ctx, s, EventToolCompleted, map[string]any{
		"tool": "breno.search", "outcome": "ok", "results": 3,
	}); err != nil {
		return nil, err
	}
	approvalID := uuid.New()
	if _, err := a.append(ctx, s, EventApprovalRequested, map[string]any{
		"approval_id": approvalID,
		"action":      "github.open_pr",
		"risk":        "medium",
		"title":       "Open a pull request",
	}); err != nil {
		return nil, err
	}
	if err := s.Transition(StatusWaitingApproval); err != nil {
		return nil, err
	}
	if err := a.store.UpdateSession(ctx, s); err != nil {
		return nil, err
	}
	return s, nil
}

// Stream replays the session events in order.
func (a *FakeAdapter) Stream(ctx context.Context, orgID, sessionID uuid.UUID, sink Sink) error {
	events, err := a.store.Events(ctx, orgID, sessionID, 0)
	if err != nil {
		return err
	}
	for _, ev := range events {
		if err := sink(ev); err != nil {
			return err
		}
	}
	return nil
}

// Decide resolves the approval. Approval emits the write step exactly once;
// rejection completes without a write. A second decision is rejected.
func (a *FakeAdapter) Decide(ctx context.Context, orgID, sessionID, approvalID uuid.UUID, approved bool, note string) error {
	s, err := a.store.GetSession(ctx, orgID, sessionID)
	if err != nil {
		return err
	}
	if s.Status.Terminal() {
		return ErrTerminal
	}
	if s.Status != StatusWaitingApproval {
		return ErrNotWaitingApproval
	}
	if _, err := a.append(ctx, s, EventApprovalDecided, map[string]any{
		"approval_id": approvalID, "approved": approved, "note": note,
	}); err != nil {
		return err
	}
	if !approved {
		if _, err := a.append(ctx, s, EventMessage, map[string]any{
			"role": "assistant", "text": "Approval was denied; no pull request was opened.",
		}); err != nil {
			return err
		}
		if err := s.Transition(StatusCompleted); err != nil {
			return err
		}
		if _, err := a.append(ctx, s, EventCompleted, map[string]any{"outcome": "denied"}); err != nil {
			return err
		}
		return a.store.UpdateSession(ctx, s)
	}
	if err := s.Transition(StatusRunning); err != nil {
		return err
	}
	if err := a.store.UpdateSession(ctx, s); err != nil {
		return err
	}
	if _, err := a.append(ctx, s, EventToolStarted, map[string]any{
		"tool": "github.open_pr", "risk": "medium",
	}); err != nil {
		return err
	}
	if _, err := a.append(ctx, s, EventToolCompleted, map[string]any{
		"tool": "github.open_pr", "outcome": "opened",
	}); err != nil {
		return err
	}
	if err := s.Transition(StatusCompleted); err != nil {
		return err
	}
	if _, err := a.append(ctx, s, EventCompleted, map[string]any{"outcome": "approved"}); err != nil {
		return err
	}
	return a.store.UpdateSession(ctx, s)
}

// Cancel stops a non-terminal session.
func (a *FakeAdapter) Cancel(ctx context.Context, orgID, sessionID uuid.UUID) error {
	s, err := a.store.GetSession(ctx, orgID, sessionID)
	if err != nil {
		return err
	}
	if s.Status.Terminal() {
		return ErrTerminal
	}
	if _, err := a.append(ctx, s, EventCancelled, map[string]any{"reason": "cancelled by user"}); err != nil {
		return err
	}
	if err := s.Transition(StatusCancelled); err != nil {
		return err
	}
	return a.store.UpdateSession(ctx, s)
}

func (a *FakeAdapter) append(ctx context.Context, s *Session, typ EventType, payload any) (Event, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return Event{}, err
	}
	return a.store.AppendEvent(ctx, s.OrgID, s.ID, typ, raw)
}
