package domain

import (
	"context"
	"encoding/json"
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

type Task struct {
	ID         uuid.UUID       `json:"id"`
	OrgID      uuid.UUID       `json:"org_id"`
	AgentName  string          `json:"agent_name"`
	Goal       string          `json:"goal"`
	Inputs     json.RawMessage `json:"inputs"`
	Outputs    json.RawMessage `json:"outputs"`
	ErrorMsg   string          `json:"error_msg,omitempty"`
	Status     TaskStatus      `json:"status"`
	DurationMS int             `json:"duration_ms"`
	Cost       float64         `json:"cost"`
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  time.Time       `json:"updated_at"`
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
