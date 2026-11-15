// Package harness is Breno's execution contract around an agent runtime.
//
// The runtime (OpenCode for coding, DSH for documents) owns the loop. Breno
// owns the durable session, the event log, the approval bridge and the
// budget. A session is persisted before it starts and every event is appended
// in order, so a crash resumes from the last sequence instead of replaying
// side effects.
package harness

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Status is the durable state of one employee session.
type Status string

const (
	StatusQueued          Status = "queued"
	StatusRunning         Status = "running"
	StatusWaitingApproval Status = "waiting_approval"
	StatusCompleted       Status = "completed"
	StatusFailed          Status = "failed"
	StatusCancelled       Status = "cancelled"
)

// Valid reports whether s is a known status.
func (s Status) Valid() bool {
	switch s {
	case StatusQueued, StatusRunning, StatusWaitingApproval,
		StatusCompleted, StatusFailed, StatusCancelled:
		return true
	default:
		return false
	}
}

// Terminal reports whether no further transition is allowed.
func (s Status) Terminal() bool {
	return s == StatusCompleted || s == StatusFailed || s == StatusCancelled
}

var transitions = map[Status]map[Status]bool{
	StatusQueued:          {StatusRunning: true, StatusCancelled: true, StatusFailed: true},
	StatusRunning:         {StatusWaitingApproval: true, StatusCompleted: true, StatusFailed: true, StatusCancelled: true},
	StatusWaitingApproval: {StatusRunning: true, StatusCompleted: true, StatusFailed: true, StatusCancelled: true},
	StatusCompleted:       {},
	StatusFailed:          {},
	StatusCancelled:       {},
}

// CanTransition reports whether from -> to is a legal state change.
func CanTransition(from, to Status) bool {
	next, ok := transitions[from]
	return ok && next[to]
}

// Session is one employee run.
//
// EmployeeID/EmployeeVersion identify the governed definition and the exact
// version that ran. Harness/HarnessVersion identify the runtime binary/profile
// so a trace can be reproduced.
type Session struct {
	ID               uuid.UUID       `json:"id"`
	OrgID            uuid.UUID       `json:"org_id"`
	EmployeeID       *uuid.UUID      `json:"employee_id,omitempty"`
	EmployeeVersion  *int            `json:"employee_version,omitempty"`
	CreatedBy        *uuid.UUID      `json:"created_by,omitempty"`
	Harness          string          `json:"harness"`
	HarnessVersion   string          `json:"harness_version"`
	RuntimeSessionID string          `json:"runtime_session_id,omitempty"`
	Status           Status          `json:"status"`
	Task             string          `json:"task"`
	Context          json.RawMessage `json:"context"`
	ModelProvider    string          `json:"model_provider"`
	Model            string          `json:"model"`
	BudgetCoins      int             `json:"budget_coins"`
	SpentCoins       int             `json:"spent_coins"`
	Error            string          `json:"error,omitempty"`
	CreatedAt        time.Time       `json:"created_at"`
	StartedAt        *time.Time      `json:"started_at,omitempty"`
	EndedAt          *time.Time      `json:"ended_at,omitempty"`
	LastHeartbeatAt  *time.Time      `json:"last_heartbeat_at,omitempty"`
}

// Validate checks the invariants every durable session must satisfy.
func (s *Session) Validate() error {
	if s == nil {
		return errors.New("harness: nil session")
	}
	if s.ID == uuid.Nil {
		return errors.New("harness: session id is required")
	}
	if s.OrgID == uuid.Nil {
		return errors.New("harness: org id is required")
	}
	if !s.Status.Valid() {
		return fmt.Errorf("harness: unknown status %q", s.Status)
	}
	if s.Harness == "" {
		return errors.New("harness: harness name is required")
	}
	if s.Task == "" {
		return errors.New("harness: task is required")
	}
	if s.BudgetCoins < 0 || s.SpentCoins < 0 {
		return errors.New("harness: coin amounts cannot be negative")
	}
	if s.EmployeeVersion != nil && *s.EmployeeVersion <= 0 {
		return errors.New("harness: employee version must be positive")
	}
	return nil
}

// Transition validates and applies a state change.
func (s *Session) Transition(to Status) error {
	if !CanTransition(s.Status, to) {
		return fmt.Errorf("harness: cannot transition %s -> %s", s.Status, to)
	}
	s.Status = to
	now := time.Now().UTC()
	if to == StatusRunning && s.StartedAt == nil {
		s.StartedAt = &now
	}
	if to.Terminal() && s.EndedAt == nil {
		s.EndedAt = &now
	}
	return nil
}
