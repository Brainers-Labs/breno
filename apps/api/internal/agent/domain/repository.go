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
	GetVersionByID(ctx context.Context, versionID uuid.UUID) (*WorkflowVersion, error)

	SaveRun(ctx context.Context, r *WorkflowRun) error
	GetRun(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*WorkflowRun, error)
	GetRunByID(ctx context.Context, id uuid.UUID) (*WorkflowRun, error)
	ListRuns(ctx context.Context, orgID uuid.UUID) ([]*WorkflowRun, error)
	// ListRunsByStatus is cross-org; used for boot-time crash recovery.
	ListRunsByStatus(ctx context.Context, status WorkflowRunStatus) ([]*WorkflowRun, error)

	SaveStep(ctx context.Context, s *WorkflowStep) error
	GetStep(ctx context.Context, id uuid.UUID) (*WorkflowStep, error)
	GetStepByNode(ctx context.Context, runID uuid.UUID, nodeID string) (*WorkflowStep, error)
	ListSteps(ctx context.Context, runID uuid.UUID) ([]*WorkflowStep, error)

	// G6 Intelligence Core
	SaveGoal(ctx context.Context, g *Goal) error
	GetGoal(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*Goal, error)
	GetGoalByID(ctx context.Context, id uuid.UUID) (*Goal, error)
	ListGoals(ctx context.Context, orgID uuid.UUID) ([]*Goal, error)

	SaveDecision(ctx context.Context, d *Decision) error
	GetDecision(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*Decision, error)
	ListDecisions(ctx context.Context, orgID uuid.UUID) ([]*Decision, error)
	GetDecisionByGoal(ctx context.Context, orgID uuid.UUID, goalID uuid.UUID) (*Decision, error)

	SavePlan(ctx context.Context, p *Plan) error
	GetPlan(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*Plan, error)
	GetPlanByVersion(ctx context.Context, orgID uuid.UUID, goalID uuid.UUID, version int) (*Plan, error)
	ListPlansByGoal(ctx context.Context, orgID uuid.UUID, goalID uuid.UUID) ([]*Plan, error)

	SaveReflection(ctx context.Context, r *Reflection) error
	GetReflectionByRun(ctx context.Context, orgID uuid.UUID, runID uuid.UUID) ([]*Reflection, error)
}
