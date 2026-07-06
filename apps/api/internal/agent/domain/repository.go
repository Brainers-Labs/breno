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
}
