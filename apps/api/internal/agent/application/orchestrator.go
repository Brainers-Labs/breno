package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"company-brain/api/internal/agent/domain"
	memoryApp "company-brain/api/internal/intelligence/memory/application"
	memoryDom "company-brain/api/internal/intelligence/memory/domain"
	"company-brain/api/internal/observability/metrics"
	"github.com/google/uuid"
)

const (
	defaultOrchestratorWorkers   = 32
	defaultOrchestratorQueueSize = 1000
)

// ErrOrchestratorBusy is returned when the bounded work queue is full. It is
// backpressure, not failure: the caller should retry (HTTP 429).
var ErrOrchestratorBusy = errors.New("orchestrator work queue is full")

type taskJob struct {
	taskID uuid.UUID
	orgID  uuid.UUID
	agent  domain.Agent
}

// Meter records per-org usage for billing (H5.4). Narrow interface so this
// package takes no dependency on the metering package.
type Meter interface {
	Record(ctx context.Context, orgID, metric string, quantity int64)
}

type Orchestrator struct {
	repo     domain.Repository
	registry *AgentRegistry
	memory   *memoryApp.MemoryEngine
	meter    Meter

	jobs    chan taskJob
	workers int
	wg      sync.WaitGroup
	stop    chan struct{}
	once    sync.Once
}

// SetMeter enables usage metering of agent task submissions.
func (o *Orchestrator) SetMeter(m Meter) { o.meter = m }

func NewOrchestrator(repo domain.Repository, registry *AgentRegistry, memory *memoryApp.MemoryEngine) *Orchestrator {
	o := &Orchestrator{
		repo:     repo,
		registry: registry,
		memory:   memory,
		jobs:     make(chan taskJob, defaultOrchestratorQueueSize),
		workers:  defaultOrchestratorWorkers,
		stop:     make(chan struct{}),
	}
	o.Start()
	return o
}

func (o *Orchestrator) GetRegistry() *AgentRegistry {
	return o.registry
}

// Start launches the fixed worker pool. Idempotent. Bounding the worker count
// and queue size means a burst of submissions can no longer spawn unbounded
// goroutines, each holding a 5-minute execution timeout (audit Q-3).
func (o *Orchestrator) Start() {
	o.once.Do(func() {
		for i := 0; i < o.workers; i++ {
			o.wg.Add(1)
			go o.worker()
		}
	})
}

// Stop drains the worker pool.
func (o *Orchestrator) Stop() {
	close(o.stop)
	o.wg.Wait()
}

func (o *Orchestrator) worker() {
	defer o.wg.Done()
	for {
		select {
		case <-o.stop:
			return
		case job := <-o.jobs:
			metrics.SetAgentQueueDepth(len(o.jobs))
			o.runTask(job.taskID, job.orgID, job.agent)
		}
	}
}

func (o *Orchestrator) SubmitTask(ctx context.Context, orgID uuid.UUID, agentName string, goal string, inputs json.RawMessage) (*domain.Task, error) {
	agent, err := o.registry.Get(agentName)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	t := &domain.Task{
		ID:        uuid.New(),
		OrgID:     orgID,
		AgentName: agentName,
		Goal:      goal,
		Inputs:    inputs,
		Outputs:   json.RawMessage("{}"),
		Status:    domain.StatusPending,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if errSave := o.repo.SaveTask(ctx, t); errSave != nil {
		return nil, errSave
	}

	// Enqueue for a worker. When the bounded queue is full, apply
	// backpressure rather than spawning an unbounded goroutine.
	select {
	case o.jobs <- taskJob{taskID: t.ID, orgID: orgID, agent: agent}:
		metrics.SetAgentQueueDepth(len(o.jobs))
		if o.meter != nil {
			o.meter.Record(ctx, orgID.String(), "agent_run", 1)
		}
	default:
		metrics.CountAgentTaskRejected()
		t.Status = domain.StatusFailed
		t.ErrorMsg = ErrOrchestratorBusy.Error()
		_ = o.repo.SaveTask(ctx, t)
		return t, ErrOrchestratorBusy
	}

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
