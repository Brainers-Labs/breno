package actions

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Status of an action through the approval → execution gate.
type Status string

const (
	StatusPending          Status = "pending"
	StatusRequiresApproval Status = "requires_approval"
	StatusApproved         Status = "approved"
	StatusExecuted         Status = "executed"
	StatusDenied           Status = "denied"
)

// Action is the write-back operation record — persisted like bridge_requests.
type Action struct {
	ID           uuid.UUID       `json:"id"`
	WorkspaceID  uuid.UUID       `json:"workspace_id"`
	ActorID      uuid.UUID       `json:"actor_id"`
	ConnectorKey string          `json:"connector_key"`
	ActionName   string          `json:"action_name"`
	Payload      json.RawMessage `json:"payload"`
	Status       Status          `json:"status"`
	LadderLevel  int             `json:"ladder_level"`
	Result       json.RawMessage `json:"result,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
	ApprovedAt   *time.Time      `json:"approved_at,omitempty"`
	ExecutedAt   *time.Time      `json:"executed_at,omitempty"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

// RequiresApproval reports whether ladder level needs human gate (2 Prepare, 3 Ask).
func (a *Action) RequiresApproval() bool { return a.LadderLevel >= 2 }

// IsApproved reports ready-to-execute state.
func (a *Action) IsApproved() bool { return a.Status == StatusApproved }

// IsTerminal reports final states.
func (a *Action) IsTerminal() bool {
	return a.Status == StatusExecuted || a.Status == StatusDenied
}

// IsValidStatus reports known status values.
func IsValidStatus(s string) bool {
	switch Status(s) {
	case StatusPending, StatusRequiresApproval, StatusApproved, StatusExecuted, StatusDenied:
		return true
	default:
		return false
	}
}
