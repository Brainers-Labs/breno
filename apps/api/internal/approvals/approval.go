// Package approvals is Breno's single approval system: connector actions and
// workflow approval gates alike wait here for a person with authority, carry
// the exact payload and evidence the approver saw, expire, and record the
// decision. Who may decide is actionpolicy.MayDecide — never a model.
package approvals

import (
	"encoding/json"
	"errors"
	"time"

	"company-brain/api/internal/governance/actionpolicy"

	"github.com/google/uuid"
)

// Status of an approval.
type Status string

const (
	StatusPending   Status = "pending"
	StatusApproved  Status = "approved"
	StatusRejected  Status = "rejected"
	StatusExpired   Status = "expired"
	StatusCancelled Status = "cancelled"
)

// Subject types.
const (
	SubjectAction       = "action"
	SubjectWorkflowStep = "workflow_step"
	// SubjectMcpCapture is a draft of knowledge proposed by a connected
	// model over MCP (internal/mcpcapture). The subject id is the draft id.
	SubjectMcpCapture = "mcp_capture"
	// SubjectHarnessSession is a governed employee session asking to take a
	// consequential step. The subject id is agent_sessions.id.
	SubjectHarnessSession = "harness_session"
)

// Approval is one request for a human decision.
type Approval struct {
	ID                  uuid.UUID         `json:"id"`
	OrgID               uuid.UUID         `json:"org_id"`
	SubjectType         string            `json:"subject_type"`
	SubjectID           uuid.UUID         `json:"subject_id"`
	Title               string            `json:"title"`
	Risk                actionpolicy.Risk `json:"risk"`
	RequestedBy         *uuid.UUID        `json:"requested_by,omitempty"`
	RequestedByKind     string            `json:"requested_by_kind"`
	AgentDefinitionID   *uuid.UUID        `json:"agent_definition_id,omitempty"`
	AgentVersion        *int              `json:"agent_version,omitempty"`
	Reason              string            `json:"reason"`
	Payload             json.RawMessage   `json:"payload"`
	Evidence            json.RawMessage   `json:"evidence"`
	ApproverRoles       []string          `json:"approver_roles"`
	RequesterMayApprove bool              `json:"requester_may_approve"`
	PolicyDecision      json.RawMessage   `json:"policy_decision"`
	Status              Status            `json:"status"`
	ExpiresAt           time.Time         `json:"expires_at"`
	DecidedBy           *uuid.UUID        `json:"decided_by,omitempty"`
	DecidedAt           *time.Time        `json:"decided_at,omitempty"`
	DecisionNote        string            `json:"decision_note"`
	CreatedAt           time.Time         `json:"created_at"`
	UpdatedAt           time.Time         `json:"updated_at"`
}

// IsOpen reports whether a decision can still be made at now.
func (a *Approval) IsOpen(now time.Time) bool {
	return a.Status == StatusPending && now.Before(a.ExpiresAt)
}

// pending is the eligibility view of a.
func (a *Approval) pending() actionpolicy.Pending {
	p := actionpolicy.Pending{Risk: a.Risk, ApproverRoles: a.ApproverRoles, RequesterMayApprove: a.RequesterMayApprove}
	if a.RequestedBy != nil {
		p.RequestedBy = a.RequestedBy.String()
	}
	return p
}

// MayBeDecidedBy reports whether a member with role may decide a.
func (a *Approval) MayBeDecidedBy(userID uuid.UUID, role string) bool {
	return actionpolicy.MayDecide(a.pending(), userID.String(), role)
}

// Errors.
var (
	ErrNotFound       = errors.New("approval not found")
	ErrNotPending     = errors.New("approval has already been decided")
	ErrExpired        = errors.New("approval has expired")
	ErrNotEligible    = errors.New("you can't decide this approval")
	ErrInvalidInput   = errors.New("invalid approval request")
	ErrUnknownSubject = errors.New("no handler for this approval subject")
)

// Request is what a subject (an action, a workflow step) asks for.
type Request struct {
	OrgID             uuid.UUID
	SubjectType       string
	SubjectID         uuid.UUID
	Title             string
	RequestedBy       *uuid.UUID
	RequestedByKind   string
	AgentDefinitionID *uuid.UUID
	AgentVersion      *int
	Reason            string
	Payload           json.RawMessage
	Evidence          json.RawMessage
	Decision          actionpolicy.Decision
}
