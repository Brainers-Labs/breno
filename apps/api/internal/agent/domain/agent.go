package domain

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
)

type TaskStatus string

const (
	StatusPending   TaskStatus = "Pending"
	StatusRunning   TaskStatus = "Running"
	StatusSucceeded TaskStatus = "Succeeded"
	StatusFailed    TaskStatus = "Failed"
)

// MarshalJSON emits the canonical lowercase status the API and UI consume
// (pending/running/succeeded/failed). The stored values and internal
// comparisons keep the capitalized constants; only the wire form is normalized,
// so the frontend has one consistent enum to match against.
func (s TaskStatus) MarshalJSON() ([]byte, error) {
	return json.Marshal(strings.ToLower(string(s)))
}

type Task struct {
	ID    uuid.UUID `json:"id"`
	OrgID uuid.UUID `json:"org_id"`
	// UserID is the submitting user, when known — nil for workflow-driven
	// tasks and any task submitted before this field existed. NotificationAgent
	// needs it to know who "notify me" refers to in a multi-member org;
	// most agents ignore it entirely.
	UserID *uuid.UUID `json:"user_id,omitempty"`
	// AgentDefinitionID/AgentVersion identify the governed agent (and the
	// exact policy version) a task runs under; nil for an ad hoc runtime call.
	AgentDefinitionID *uuid.UUID      `json:"agent_definition_id,omitempty"`
	AgentVersion      *int            `json:"agent_version,omitempty"`
	AgentName         string          `json:"agent_name"`
	Goal              string          `json:"goal"`
	Inputs            json.RawMessage `json:"inputs"`
	Outputs           json.RawMessage `json:"outputs"`
	ErrorMsg          string          `json:"error_msg,omitempty"`
	Status            TaskStatus      `json:"status"`
	DurationMS        int             `json:"duration_ms"`
	Cost              float64         `json:"cost"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

type TaskResult struct {
	Status     TaskStatus      `json:"status"`
	Outputs    json.RawMessage `json:"outputs"`
	ErrorMsg   string          `json:"error_msg,omitempty"`
	DurationMS int             `json:"duration_ms"`
	Cost       float64         `json:"cost"`
}

type Agent interface {
	Name() string
	Role() string
	Execute(ctx context.Context, task *Task) (*TaskResult, error)
}

// ActionProposal is a connector action a governed agent wants to take. It is
// only a proposal: actionpolicy decides whether it runs, waits for approval
// or is denied.
type ActionProposal struct {
	ConnectorKey string          `json:"connector_key"`
	Action       string          `json:"action"`
	Payload      json.RawMessage `json:"payload"`
	Reason       string          `json:"reason"`
}

// ProposalOutcome is what happened to one proposal.
type ProposalOutcome struct {
	Tool       string     `json:"tool"`
	Status     string     `json:"status"` // executed | waiting_for_approval | denied | failed
	ActionID   *uuid.UUID `json:"action_id,omitempty"`
	ApprovalID *uuid.UUID `json:"approval_id,omitempty"`
	Reason     string     `json:"reason,omitempty"`
}
