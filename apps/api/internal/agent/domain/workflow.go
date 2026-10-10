package domain

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
)

type WorkflowRunStatus string

const (
	RunRunning   WorkflowRunStatus = "Running"
	RunSucceeded WorkflowRunStatus = "Succeeded"
	RunFailed    WorkflowRunStatus = "Failed"
	RunSuspended WorkflowRunStatus = "Suspended"
)

type WorkflowStepStatus string

const (
	StepPending   WorkflowStepStatus = "Pending"
	StepRunning   WorkflowStepStatus = "Running"
	StepSucceeded WorkflowStepStatus = "Succeeded"
	StepFailed    WorkflowStepStatus = "Failed"
	StepSuspended WorkflowStepStatus = "Suspended"
	StepRetrying  WorkflowStepStatus = "Retrying"
)

// MarshalJSON emits canonical lowercase run/step statuses for the API/UI
// (running/succeeded/failed/suspended/…), decoupled from the stored constants —
// so the frontend has one enum to match (including "suspended" = awaiting a
// HumanApproval gate).
func (s WorkflowRunStatus) MarshalJSON() ([]byte, error) {
	return json.Marshal(strings.ToLower(string(s)))
}

func (s WorkflowStepStatus) MarshalJSON() ([]byte, error) {
	return json.Marshal(strings.ToLower(string(s)))
}

type WorkflowTemplate struct {
	ID           uuid.UUID `json:"id"`
	OrgID        uuid.UUID `json:"org_id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	TriggerEvent string    `json:"trigger_event"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type WorkflowVersion struct {
	ID                 uuid.UUID       `json:"id"`
	WorkflowTemplateID uuid.UUID       `json:"workflow_template_id"`
	VersionNumber      int             `json:"version_number"`
	Definition         json.RawMessage `json:"definition"`
	Status             string          `json:"status"` // 'Active' | 'Draft' | 'Inactive'
	CreatedAt          time.Time       `json:"created_at"`
}

type WorkflowRun struct {
	ID                uuid.UUID         `json:"id"`
	OrgID             uuid.UUID         `json:"org_id"`
	WorkflowVersionID uuid.UUID         `json:"workflow_version_id"`
	Status            WorkflowRunStatus `json:"status"`
	Context           json.RawMessage   `json:"context"`
	TriggerSource     json.RawMessage   `json:"trigger_source"`
	DelegationGraph   json.RawMessage   `json:"delegation_graph"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`
}

type WorkflowStep struct {
	ID            uuid.UUID          `json:"id"`
	RunID         uuid.UUID          `json:"run_id"`
	NodeID        string             `json:"node_id"`
	AgentName     string             `json:"agent_name"`
	Goal          string             `json:"goal"`
	InputSchema   json.RawMessage    `json:"input_schema"`
	OutputSchema  json.RawMessage    `json:"output_schema"`
	RuntimeInput  json.RawMessage    `json:"runtime_input"`
	RuntimeOutput json.RawMessage    `json:"runtime_output"`
	Status        WorkflowStepStatus `json:"status"`
	DurationMS    int                `json:"duration_ms"`
	Cost          float64            `json:"cost"`
	ErrorMsg      string             `json:"error_msg,omitempty"`
	DependsOn     []string           `json:"depends_on"`
	StepOrder     int                `json:"step_order"`
	RetryCount    int                `json:"retry_count"`
	MaxRetries    int                `json:"max_retries"`
	// ApprovalID links a HumanApproval gate to its entry in /approvals.
	ApprovalID *uuid.UUID `json:"approval_id,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

type TransitionRule struct {
	Condition  string `json:"condition"`
	Expression string `json:"expression"`
	NextStep   string `json:"next_step"`
}

type RetryPolicy struct {
	MaxRetries int `json:"max_retries"`
	BackoffMS  int `json:"backoff_ms"`
	TimeoutMS  int `json:"timeout_ms"`
}
