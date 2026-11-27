package harness

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
)

// ErrSessionNotFound means the session does not exist in this workspace.
var ErrSessionNotFound = errors.New("harness: session not found")

// ErrNotWaitingApproval means a decision arrived for a session that is not
// paused on an approval.
var ErrNotWaitingApproval = errors.New("harness: session is not waiting for approval")

// ErrTerminal means the session already completed, failed or was cancelled.
var ErrTerminal = errors.New("harness: session is terminal")

// ErrInvalidTransition means the requested state change is not legal.
var ErrInvalidTransition = errors.New("harness: invalid state transition")

// StartRequest is what the control plane hands to a runtime adapter.
type StartRequest struct {
	OrgID           uuid.UUID
	EmployeeID      *uuid.UUID
	EmployeeVersion *int
	CreatedBy       *uuid.UUID
	Harness         string
	HarnessVersion  string
	Task            string
	Context         json.RawMessage
	ModelProvider   string
	Model           string
	BudgetCoins     int
}

// Validate checks the request before a session is created.
func (r StartRequest) Validate() error {
	if r.OrgID == uuid.Nil {
		return errors.New("harness: org id is required")
	}
	if r.Harness == "" {
		return errors.New("harness: harness name is required")
	}
	if r.Task == "" {
		return errors.New("harness: task is required")
	}
	if r.BudgetCoins < 0 {
		return errors.New("harness: budget cannot be negative")
	}
	if r.EmployeeVersion != nil && *r.EmployeeVersion <= 0 {
		return errors.New("harness: employee version must be positive")
	}
	return nil
}

// Sink receives events in sequence. Returning an error stops the stream.
type Sink func(Event) error

// Adapter is the runtime boundary. OpenCode and DSH implement it; the control
// plane never imports their internals.
type Adapter interface {
	// Start creates and persists a session, then begins the run.
	Start(ctx context.Context, req StartRequest) (*Session, error)
	// Stream replays or follows a session's events in order.
	Stream(ctx context.Context, orgID, sessionID uuid.UUID, sink Sink) error
	// Decide resolves a pending approval and resumes the session if approved.
	Decide(ctx context.Context, orgID, sessionID, approvalID uuid.UUID, approved bool, note string) error
	// Cancel stops a running session and marks it cancelled.
	Cancel(ctx context.Context, orgID, sessionID uuid.UUID) error
}
