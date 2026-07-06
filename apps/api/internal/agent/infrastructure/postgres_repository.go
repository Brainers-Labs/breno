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

// ─── Workflows ───────────────────────────────────────────────────────────────

func (r *PostgresAgentRepository) SaveTemplate(ctx context.Context, t *domain.WorkflowTemplate) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO workflow_templates (id, org_id, name, description, trigger_event, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (org_id, name) DO UPDATE SET
			description = EXCLUDED.description,
			trigger_event = EXCLUDED.trigger_event,
			updated_at = NOW()`,
		t.ID, t.OrgID, t.Name, t.Description, t.TriggerEvent, t.CreatedAt, t.UpdatedAt,
	)
	return err
}

func (r *PostgresAgentRepository) GetTemplate(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.WorkflowTemplate, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, org_id, name, description, trigger_event, created_at, updated_at
		FROM workflow_templates
		WHERE org_id = $1 AND id = $2`, orgID, id)
	var t domain.WorkflowTemplate
	err := row.Scan(&t.ID, &t.OrgID, &t.Name, &t.Description, &t.TriggerEvent, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *PostgresAgentRepository) ListTemplates(ctx context.Context, orgID uuid.UUID) ([]*domain.WorkflowTemplate, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, org_id, name, description, trigger_event, created_at, updated_at
		FROM workflow_templates
		WHERE org_id = $1`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []*domain.WorkflowTemplate
	for rows.Next() {
		var t domain.WorkflowTemplate
		if errScan := rows.Scan(&t.ID, &t.OrgID, &t.Name, &t.Description, &t.TriggerEvent, &t.CreatedAt, &t.UpdatedAt); errScan != nil {
			return nil, errScan
		}
		list = append(list, &t)
	}
	return list, nil
}

func (r *PostgresAgentRepository) GetTemplateByName(ctx context.Context, orgID uuid.UUID, name string) (*domain.WorkflowTemplate, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, org_id, name, description, trigger_event, created_at, updated_at
		FROM workflow_templates
		WHERE org_id = $1 AND name = $2`, orgID, name)
	var t domain.WorkflowTemplate
	err := row.Scan(&t.ID, &t.OrgID, &t.Name, &t.Description, &t.TriggerEvent, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *PostgresAgentRepository) SaveVersion(ctx context.Context, v *domain.WorkflowVersion) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO workflow_versions (id, workflow_template_id, version_number, definition, status, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (workflow_template_id, version_number) DO UPDATE SET
			definition = EXCLUDED.definition,
			status = EXCLUDED.status`,
		v.ID, v.WorkflowTemplateID, v.VersionNumber, v.Definition, v.Status, v.CreatedAt,
	)
	return err
}

func (r *PostgresAgentRepository) GetActiveVersion(ctx context.Context, templateID uuid.UUID) (*domain.WorkflowVersion, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, workflow_template_id, version_number, definition, status, created_at
		FROM workflow_versions
		WHERE workflow_template_id = $1 AND status = 'Active'
		LIMIT 1`, templateID)
	var v domain.WorkflowVersion
	err := row.Scan(&v.ID, &v.WorkflowTemplateID, &v.VersionNumber, &v.Definition, &v.Status, &v.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func (r *PostgresAgentRepository) SaveRun(ctx context.Context, run *domain.WorkflowRun) error {
	if run.Context == nil {
		run.Context = []byte("{}")
	}
	if run.TriggerSource == nil {
		run.TriggerSource = []byte("{}")
	}
	if run.DelegationGraph == nil {
		run.DelegationGraph = []byte("{}")
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO workflow_runs (id, org_id, workflow_version_id, status, context, trigger_source, delegation_graph, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (id) DO UPDATE SET
			status = EXCLUDED.status,
			context = EXCLUDED.context,
			delegation_graph = EXCLUDED.delegation_graph,
			updated_at = NOW()`,
		run.ID, run.OrgID, run.WorkflowVersionID, run.Status, run.Context, run.TriggerSource, run.DelegationGraph, run.CreatedAt, run.UpdatedAt,
	)
	return err
}

func (r *PostgresAgentRepository) GetRun(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.WorkflowRun, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, org_id, workflow_version_id, status, context, trigger_source, delegation_graph, created_at, updated_at
		FROM workflow_runs
		WHERE org_id = $1 AND id = $2`, orgID, id)
	var run domain.WorkflowRun
	err := row.Scan(&run.ID, &run.OrgID, &run.WorkflowVersionID, (*string)(&run.Status), &run.Context, &run.TriggerSource, &run.DelegationGraph, &run.CreatedAt, &run.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &run, nil
}

func (r *PostgresAgentRepository) GetRunByID(ctx context.Context, id uuid.UUID) (*domain.WorkflowRun, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, org_id, workflow_version_id, status, context, trigger_source, delegation_graph, created_at, updated_at
		FROM workflow_runs
		WHERE id = $1`, id)
	var run domain.WorkflowRun
	err := row.Scan(&run.ID, &run.OrgID, &run.WorkflowVersionID, (*string)(&run.Status), &run.Context, &run.TriggerSource, &run.DelegationGraph, &run.CreatedAt, &run.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &run, nil
}

func (r *PostgresAgentRepository) ListRuns(ctx context.Context, orgID uuid.UUID) ([]*domain.WorkflowRun, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, org_id, workflow_version_id, status, context, trigger_source, delegation_graph, created_at, updated_at
		FROM workflow_runs
		WHERE org_id = $1
		ORDER BY created_at DESC`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []*domain.WorkflowRun
	for rows.Next() {
		var run domain.WorkflowRun
		if errScan := rows.Scan(&run.ID, &run.OrgID, &run.WorkflowVersionID, (*string)(&run.Status), &run.Context, &run.TriggerSource, &run.DelegationGraph, &run.CreatedAt, &run.UpdatedAt); errScan != nil {
			return nil, errScan
		}
		list = append(list, &run)
	}
	return list, nil
}

func (r *PostgresAgentRepository) SaveStep(ctx context.Context, s *domain.WorkflowStep) error {
	if s.InputSchema == nil {
		s.InputSchema = []byte("{}")
	}
	if s.OutputSchema == nil {
		s.OutputSchema = []byte("{}")
	}
	if s.RuntimeInput == nil {
		s.RuntimeInput = []byte("{}")
	}
	if s.RuntimeOutput == nil {
		s.RuntimeOutput = []byte("{}")
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO workflow_steps (
			id, run_id, node_id, agent_name, goal, input_schema, output_schema, runtime_input, runtime_output,
			status, duration_ms, cost, error_msg, depends_on, step_order, retry_count, max_retries, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)
		ON CONFLICT (run_id, node_id) DO UPDATE SET
			runtime_input = EXCLUDED.runtime_input,
			runtime_output = EXCLUDED.runtime_output,
			status = EXCLUDED.status,
			duration_ms = EXCLUDED.duration_ms,
			cost = EXCLUDED.cost,
			error_msg = EXCLUDED.error_msg,
			retry_count = EXCLUDED.retry_count,
			updated_at = NOW()`,
		s.ID, s.RunID, s.NodeID, s.AgentName, s.Goal, s.InputSchema, s.OutputSchema, s.RuntimeInput, s.RuntimeOutput,
		s.Status, s.DurationMS, s.Cost, s.ErrorMsg, s.DependsOn, s.StepOrder, s.RetryCount, s.MaxRetries, s.CreatedAt, s.UpdatedAt,
	)
	return err
}

func (r *PostgresAgentRepository) GetStep(ctx context.Context, id uuid.UUID) (*domain.WorkflowStep, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, run_id, node_id, agent_name, goal, input_schema, output_schema, runtime_input, runtime_output,
		       status, duration_ms, cost, error_msg, depends_on, step_order, retry_count, max_retries, created_at, updated_at
		FROM workflow_steps
		WHERE id = $1`, id)
	var s domain.WorkflowStep
	err := row.Scan(&s.ID, &s.RunID, &s.NodeID, &s.AgentName, &s.Goal, &s.InputSchema, &s.OutputSchema, &s.RuntimeInput, &s.RuntimeOutput,
		(*string)(&s.Status), &s.DurationMS, &s.Cost, &s.ErrorMsg, &s.DependsOn, &s.StepOrder, &s.RetryCount, &s.MaxRetries, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *PostgresAgentRepository) GetStepByNode(ctx context.Context, runID uuid.UUID, nodeID string) (*domain.WorkflowStep, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, run_id, node_id, agent_name, goal, input_schema, output_schema, runtime_input, runtime_output,
		       status, duration_ms, cost, error_msg, depends_on, step_order, retry_count, max_retries, created_at, updated_at
		FROM workflow_steps
		WHERE run_id = $1 AND node_id = $2`, runID, nodeID)
	var s domain.WorkflowStep
	err := row.Scan(&s.ID, &s.RunID, &s.NodeID, &s.AgentName, &s.Goal, &s.InputSchema, &s.OutputSchema, &s.RuntimeInput, &s.RuntimeOutput,
		(*string)(&s.Status), &s.DurationMS, &s.Cost, &s.ErrorMsg, &s.DependsOn, &s.StepOrder, &s.RetryCount, &s.MaxRetries, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *PostgresAgentRepository) ListSteps(ctx context.Context, runID uuid.UUID) ([]*domain.WorkflowStep, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, run_id, node_id, agent_name, goal, input_schema, output_schema, runtime_input, runtime_output,
		       status, duration_ms, cost, error_msg, depends_on, step_order, retry_count, max_retries, created_at, updated_at
		FROM workflow_steps
		WHERE run_id = $1
		ORDER BY step_order ASC`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []*domain.WorkflowStep
	for rows.Next() {
		var s domain.WorkflowStep
		errScan := rows.Scan(&s.ID, &s.RunID, &s.NodeID, &s.AgentName, &s.Goal, &s.InputSchema, &s.OutputSchema, &s.RuntimeInput, &s.RuntimeOutput,
			(*string)(&s.Status), &s.DurationMS, &s.Cost, &s.ErrorMsg, &s.DependsOn, &s.StepOrder, &s.RetryCount, &s.MaxRetries, &s.CreatedAt, &s.UpdatedAt)
		if errScan != nil {
			return nil, errScan
		}
		list = append(list, &s)
	}
	return list, nil
}

