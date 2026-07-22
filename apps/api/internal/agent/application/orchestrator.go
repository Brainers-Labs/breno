package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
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

func (o *Orchestrator) SubmitTask(ctx context.Context, orgID uuid.UUID, userID *uuid.UUID, agentName string, goal string, inputs json.RawMessage) (*domain.Task, error) {
	agent, err := o.registry.Get(agentName)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	t := &domain.Task{
		ID:        uuid.New(),
		OrgID:     orgID,
		UserID:    userID,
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

	// Idempotency: a re-delivered job for an already-succeeded task is a no-op,
	// so a duplicate enqueue never re-runs (and re-bills) completed work.
	if t.Status == domain.StatusSucceeded {
		return
	}

	t.Status = domain.StatusRunning
	t.UpdatedAt = time.Now()
	_ = o.repo.SaveTask(ctx, t)

	startTime := time.Now()

	// Execute with bounded retries on transient failures (network/timeout/rate
	// limit/5xx). Permanent errors (bad key, 4xx) fail fast — retrying wastes
	// tokens and latency.
	var result *domain.TaskResult
	var errExec error
	attempt := 0
	for {
		attempt++
		result, errExec = agent.Execute(ctx, t)
		failMsg := ""
		if errExec != nil {
			failMsg = errExec.Error()
		} else if result != nil && result.Status == domain.StatusFailed {
			failMsg = result.ErrorMsg
		}
		if failMsg == "" || attempt > maxTaskRetries || !isTransientErr(failMsg) {
			break
		}
		metrics.CountAgentTaskRetried()
		backoff := time.Duration(attempt*attempt) * 500 * time.Millisecond
		select {
		case <-ctx.Done():
			// timed out mid-backoff; fall through and record the last failure
		case <-time.After(backoff):
		}
	}
	duration := time.Since(startTime)
	retries := attempt - 1

	if errExec != nil {
		t.Status = domain.StatusFailed
		t.ErrorMsg = errExec.Error()
		t.DurationMS = int(duration.Milliseconds())
		t.UpdatedAt = time.Now()
		_ = o.repo.SaveTask(ctx, t)
		o.recordExecution(ctx, orgID, agent, t, retries)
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

	// Meter successful runs' cost (micro-dollars) for billing/usage.
	if o.meter != nil && t.Status == domain.StatusSucceeded {
		o.meter.Record(ctx, orgID.String(), "agent_cost_micro", int64(t.Cost*1e6))
	}

	o.recordExecution(ctx, orgID, agent, t, retries)
}

// maxTaskRetries bounds transient-error retries per agent task.
const maxTaskRetries = 2

// isTransientErr reports whether an error message looks retryable (transport,
// timeout, rate limit, 5xx) versus permanent (bad key, 4xx, validation).
func isTransientErr(msg string) bool {
	m := strings.ToLower(msg)
	for _, k := range []string{
		"timeout", "timed out", "deadline exceeded", "connection refused",
		"connection reset", "no such host", "http request failed", "rate limit",
		"429", "500", "502", "503", "504", "temporarily", "unexpected eof",
		"network is unreachable", "no route to host", "i/o timeout", "dial tcp",
	} {
		if strings.Contains(m, k) {
			return true
		}
	}
	return false
}

// recordExecution writes the task outcome to Execution Memory for reflection.
func (o *Orchestrator) recordExecution(ctx context.Context, orgID uuid.UUID, agent domain.Agent, t *domain.Task, retries int) {
	if o.memory == nil {
		return
	}
	_ = o.memory.RecordExecution(ctx, &memoryDom.ExecutionMemory{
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
		Actions:    []memoryDom.ExecutionAction{{Action: "Execute", Status: string(t.Status)}},
		Results:    t.Outputs,
		Retries:    retries,
		DurationMS: t.DurationMS,
		Cost:       t.Cost,
		CreatedAt:  time.Now(),
	})
}
