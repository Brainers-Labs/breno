package application

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"company-brain/api/internal/agent/domain"
	memoryApp "company-brain/api/internal/intelligence/memory/application"
	memoryDom "company-brain/api/internal/intelligence/memory/domain"
)

type Orchestrator struct {
	repo     domain.Repository
	registry *AgentRegistry
	memory   *memoryApp.MemoryEngine
}

func NewOrchestrator(repo domain.Repository, registry *AgentRegistry, memory *memoryApp.MemoryEngine) *Orchestrator {
	return &Orchestrator{
		repo:     repo,
		registry: registry,
		memory:   memory,
	}
}

func (o *Orchestrator) GetRegistry() *AgentRegistry {
	return o.registry
}

func (o *Orchestrator) SubmitTask(ctx context.Context, orgID uuid.UUID, agentName string, goal string, inputs json.RawMessage) (*domain.Task, error) {
	agent, err := o.registry.Get(agentName)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	t := &domain.Task{
		ID:         uuid.New(),
		OrgID:      orgID,
		AgentName:  agentName,
		Goal:       goal,
		Inputs:     inputs,
		Outputs:    json.RawMessage("{}"),
		Status:     domain.StatusPending,
		CreatedAt:  now,
		UpdatedAt:  now,
	}

	if errSave := o.repo.SaveTask(ctx, t); errSave != nil {
		return nil, errSave
	}

	// Trigger Execution Asynchronously
	go o.runTask(t.ID, orgID, agent)

	return t, nil
}

func (o *Orchestrator) GetTask(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.Task, error) {
	return o.repo.GetTask(ctx, orgID, id)
}

func (o *Orchestrator) ListTasks(ctx context.Context, orgID uuid.UUID, agentName string) ([]*domain.Task, error) {
	return o.repo.ListTasks(ctx, orgID, agentName)
}

func (o *Orchestrator) runTask(taskID uuid.UUID, orgID uuid.UUID, agent domain.Agent) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	t, err := o.repo.GetTask(ctx, orgID, taskID)
	if err != nil {
		return
	}

	t.Status = domain.StatusRunning
	t.UpdatedAt = time.Now()
	_ = o.repo.SaveTask(ctx, t)

	startTime := time.Now()
	result, errExec := agent.Execute(ctx, t)
	duration := time.Since(startTime)

	if errExec != nil {
		t.Status = domain.StatusFailed
		t.ErrorMsg = errExec.Error()
		t.DurationMS = int(duration.Milliseconds())
		_ = o.repo.SaveTask(ctx, t)
		return
	}

	t.Status = result.Status
	t.Outputs = result.Outputs
	t.ErrorMsg = result.ErrorMsg
	t.DurationMS = result.DurationMS
	if t.DurationMS == 0 {
		t.DurationMS = int(duration.Milliseconds())
	}
	t.Cost = result.Cost
	t.UpdatedAt = time.Now()
	_ = o.repo.SaveTask(ctx, t)

	// Record to Execution Memory in Memory Engine
	execRec := &memoryDom.ExecutionMemory{
		ID:          uuid.New(),
		OrgID:       orgID,
		AgentName:   agent.Name(),
		ActionTaken: "TaskExecution",
		Status:      string(t.Status),
		Goal:        t.Goal,
		Plan: []memoryDom.ExecutionPlanStep{
			{Step: "ExecutionStart", Desc: "Triggered execution via Orchestrator"},
			{Step: "ExecutionComplete", Desc: fmt.Sprintf("Duration: %d ms", t.DurationMS)},
		},
		Actions: []memoryDom.ExecutionAction{
			{Action: "Execute", Status: string(t.Status)},
		},
		Results:    t.Outputs,
		Retries:    0,
		DurationMS: t.DurationMS,
		Cost:       t.Cost,
		CreatedAt:  time.Now(),
	}
	_ = o.memory.RecordExecution(ctx, execRec)
}
