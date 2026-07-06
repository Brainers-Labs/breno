package infrastructure

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"company-brain/api/internal/agent/domain"
)

type PostgresAgentRepository struct {
	db *pgxpool.Pool
}

func NewPostgresAgentRepository(db *pgxpool.Pool) *PostgresAgentRepository {
	return &PostgresAgentRepository{db: db}
}

// ─── Tasks ──────────────────────────────────────────────────────────────────

func (r *PostgresAgentRepository) SaveTask(ctx context.Context, t *domain.Task) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO agent_tasks (
			id, org_id, agent_name, goal, inputs, outputs, error_msg, status, duration_ms, cost, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (id) DO UPDATE SET
			outputs = EXCLUDED.outputs,
			error_msg = EXCLUDED.error_msg,
			status = EXCLUDED.status,
			duration_ms = EXCLUDED.duration_ms,
			cost = EXCLUDED.cost,
			updated_at = NOW()`,
		t.ID, t.OrgID, t.AgentName, t.Goal, t.Inputs, t.Outputs, t.ErrorMsg, t.Status, t.DurationMS, t.Cost, t.CreatedAt, t.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to save agent task: %w", err)
	}
	return nil
}

func (r *PostgresAgentRepository) GetTask(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.Task, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, org_id, agent_name, goal, inputs, outputs, error_msg, status, duration_ms, cost, created_at, updated_at
		FROM agent_tasks
		WHERE org_id = $1 AND id = $2`, orgID, id)

	var t domain.Task
	err := row.Scan(
		&t.ID, &t.OrgID, &t.AgentName, &t.Goal, &t.Inputs, &t.Outputs, &t.ErrorMsg, &t.Status, &t.DurationMS, &t.Cost, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *PostgresAgentRepository) ListTasks(ctx context.Context, orgID uuid.UUID, agentName string) ([]*domain.Task, error) {
	var rows QueryRows
	var err error

	if agentName != "" {
		rows, err = r.db.Query(ctx, `
			SELECT id, org_id, agent_name, goal, inputs, outputs, error_msg, status, duration_ms, cost, created_at, updated_at
			FROM agent_tasks
			WHERE org_id = $1 AND agent_name = $2`, orgID, agentName)
	} else {
		rows, err = r.db.Query(ctx, `
			SELECT id, org_id, agent_name, goal, inputs, outputs, error_msg, status, duration_ms, cost, created_at, updated_at
			FROM agent_tasks
			WHERE org_id = $1`, orgID)
	}

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []*domain.Task
	for rows.Next() {
		var t domain.Task
		errScan := rows.Scan(
			&t.ID, &t.OrgID, &t.AgentName, &t.Goal, &t.Inputs, &t.Outputs, &t.ErrorMsg, &t.Status, &t.DurationMS, &t.Cost, &t.CreatedAt, &t.UpdatedAt,
		)
		if errScan != nil {
			return nil, errScan
		}
		list = append(list, &t)
	}
	return list, nil
}

// Interface Helper
type QueryRows interface {
	Next() bool
	Scan(dest ...interface{}) error
	Close()
}

// ─── Messages ────────────────────────────────────────────────────────────────

func (r *PostgresAgentRepository) SaveMessage(ctx context.Context, m *domain.AgentMessage) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO agent_messages (
			id, org_id, task_id, sender, recipient, payload, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		m.ID, m.OrgID, m.TaskID, m.Sender, m.Recipient, m.Payload, m.CreatedAt,
	)
	return err
}

func (r *PostgresAgentRepository) ListMessages(ctx context.Context, taskID uuid.UUID) ([]*domain.AgentMessage, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, org_id, task_id, sender, recipient, payload, created_at
		FROM agent_messages
		WHERE task_id = $1`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []*domain.AgentMessage
	for rows.Next() {
		var m domain.AgentMessage
		errScan := rows.Scan(
			&m.ID, &m.OrgID, &m.TaskID, &m.Sender, &m.Recipient, &m.Payload, &m.CreatedAt,
		)
		if errScan != nil {
			return nil, errScan
		}
		list = append(list, &m)
	}
	return list, nil
}
