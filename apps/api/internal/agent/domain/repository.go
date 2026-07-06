package domain

import (
	"context"

	"github.com/google/uuid"
)

type Repository interface {
	// Tasks
	SaveTask(ctx context.Context, t *Task) error
	GetTask(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*Task, error)
	ListTasks(ctx context.Context, orgID uuid.UUID, agentName string) ([]*Task, error)

	// Messages
	SaveMessage(ctx context.Context, m *AgentMessage) error
	ListMessages(ctx context.Context, taskID uuid.UUID) ([]*AgentMessage, error)

	// Workflows
	SaveTemplate(ctx context.Context, t *WorkflowTemplate) error
	GetTemplate(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*WorkflowTemplate, error)
	ListTemplates(ctx context.Context, orgID uuid.UUID) ([]*WorkflowTemplate, error)
	GetTemplateByName(ctx context.Context, orgID uuid.UUID, name string) (*WorkflowTemplate, error)

	SaveVersion(ctx context.Context, v *WorkflowVersion) error
	GetActiveVersion(ctx context.Context, templateID uuid.UUID) (*WorkflowVersion, error)

	SaveRun(ctx context.Context, r *WorkflowRun) error
	GetRun(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*WorkflowRun, error)
	GetRunByID(ctx context.Context, id uuid.UUID) (*WorkflowRun, error)
	ListRuns(ctx context.Context, orgID uuid.UUID) ([]*WorkflowRun, error)

	SaveStep(ctx context.Context, s *WorkflowStep) error
	GetStep(ctx context.Context, id uuid.UUID) (*WorkflowStep, error)
	GetStepByNode(ctx context.Context, runID uuid.UUID, nodeID string) (*WorkflowStep, error)
	ListSteps(ctx context.Context, runID uuid.UUID) ([]*WorkflowStep, error)
}
