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
	// StatusExpired: its approval lapsed, so it can never run.
	StatusExpired Status = "expired"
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
	// LadderLevel is kept for older clients: 3 when the action waited for an
	// approval, 1 when policy let it run directly.
	LadderLevel int `json:"ladder_level"`
	// Risk is the registered risk of the connector action (raised one level
	// for confidential content).
	Risk string `json:"risk,omitempty"`
	// RequestedByKind is "user" for a person's own action, "agent" for one an
	// agent proposed on behalf of ActorID (the person who launched it).
	RequestedByKind   string     `json:"requested_by_kind"`
	AgentDefinitionID *uuid.UUID `json:"agent_definition_id,omitempty"`
	AgentVersion      *int       `json:"agent_version,omitempty"`
	ApprovalID        *uuid.UUID `json:"approval_id,omitempty"`
	// Reason the action was proposed (shown to the approver).
	Reason     string          `json:"reason,omitempty"`
	Result     json.RawMessage `json:"result,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
	ApprovedAt *time.Time      `json:"approved_at,omitempty"`
	ExecutedAt *time.Time      `json:"executed_at,omitempty"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

// RequiresApproval reports whether the action is waiting for a decision.
func (a *Action) RequiresApproval() bool {
	return a.Status == StatusPending || a.Status == StatusRequiresApproval
}

// IsApproved reports ready-to-execute state.
func (a *Action) IsApproved() bool { return a.Status == StatusApproved }

// IsTerminal reports final states.
func (a *Action) IsTerminal() bool {
	return a.Status == StatusExecuted || a.Status == StatusDenied || a.Status == StatusExpired
}

// IsValidStatus reports known status values.
func IsValidStatus(s string) bool {
	switch Status(s) {
	case StatusPending, StatusRequiresApproval, StatusApproved, StatusExecuted, StatusDenied, StatusExpired:
		return true
	default:
		return false
	}
}
