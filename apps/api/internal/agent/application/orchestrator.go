package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"company-brain/api/internal/agent/domain"
	aiProviders "company-brain/api/internal/ai/providers"
	"company-brain/api/internal/infrastructure/database/postgres"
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

// Billing charges the coin wallet for agent runs (ADR-014): reserved at
// submit time, settled once the actual cost is known. Narrow interface
// (satisfied structurally by *billing.Service) so this package takes no
// dependency on the billing package.
type Billing interface {
	Debit(ctx context.Context, orgID uuid.UUID, coins int64, idempotencyKey, reason string) error
	Refund(ctx context.Context, orgID uuid.UUID, coins int64, idempotencyKey, reason string) error
}

// agentRunReserveCoins is the minimum charge for an agent run (ADR-014's
// rate card: "Model tokens at cost × margin, minimum 2 coins") — reserved
// before the run starts, since actual cost isn't known until it finishes.
const agentRunReserveCoins = 2

// agentRunMarginMultiplier is provisional (ADR-014 flags the whole rate card
// as "to be tuned with real cost data") — a straightforward markup on raw
// model cost until real usage data justifies a different number.
const agentRunMarginMultiplier = 2.0

type Orchestrator struct {
	repo     domain.Repository
	registry *AgentRegistry
	memory   *memoryApp.MemoryEngine
	meter    Meter
	billing  Billing
	sink     ProposalSink

	jobs    chan taskJob
	workers int
	wg      sync.WaitGroup
	stop    chan struct{}
	once    sync.Once
}

// SetMeter enables usage metering of agent task submissions.
func (o *Orchestrator) SetMeter(m Meter) { o.meter = m }

// SetBilling enables coin charging for agent runs — safe to never call
// (billing stays off, exactly like every other optional integration in this
// codebase), so every existing caller keeps working unmetered.
func (o *Orchestrator) SetBilling(b Billing) { o.billing = b }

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
	return o.submit(ctx, orgID, userID, agentName, goal, inputs, nil, nil)
}

// SubmitGovernedTask runs a runtime under an agent definition's pinned
// version; its proposed actions then go through the ProposalSink.
func (o *Orchestrator) SubmitGovernedTask(ctx context.Context, orgID uuid.UUID, userID uuid.UUID, definitionID uuid.UUID, version int, runtime, goal string, inputs json.RawMessage) (*domain.Task, error) {
	return o.submit(ctx, orgID, &userID, runtime, goal, inputs, &definitionID, &version)
}

// ProposalSink routes a governed task's proposed actions through policy.
type ProposalSink interface {
	HandleProposals(ctx context.Context, t *domain.Task, proposals []domain.ActionProposal) []domain.ProposalOutcome
}

// SetProposalSink wires the governed-action path.
func (o *Orchestrator) SetProposalSink(s ProposalSink) { o.sink = s }

func (o *Orchestrator) submit(ctx context.Context, orgID uuid.UUID, userID *uuid.UUID, agentName string, goal string, inputs json.RawMessage, definitionID *uuid.UUID, version *int) (*domain.Task, error) {
	agent, err := o.registry.Get(agentName)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	t := &domain.Task{
		ID:                uuid.New(),
		OrgID:             orgID,
		UserID:            userID,
		AgentDefinitionID: definitionID,
		AgentVersion:      version,
		AgentName:         agentName,
		Goal:              goal,
		Inputs:            inputs,
		Outputs:           json.RawMessage("{}"),
		Status:            domain.StatusPending,
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	// Reserve before the task even exists — an insufficient-balance workspace
	// never gets a queued task to begin with. Settled once the run's actual
	// cost is known (runTask below settles or refunds it).
	if o.billing != nil {
		if err := o.billing.Debit(ctx, orgID, agentRunReserveCoins, "agent_reserve_"+t.ID.String(), "agent run reserved"); err != nil {
			return nil, err
		}
	}

	if errSave := o.repo.SaveTask(ctx, t); errSave != nil {
		if o.billing != nil {
			_ = o.billing.Refund(ctx, orgID, agentRunReserveCoins, "agent_reserve_refund_"+t.ID.String(), "task could not be saved")
		}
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
		if o.billing != nil {
			_ = o.billing.Refund(ctx, orgID, agentRunReserveCoins, "agent_reserve_refund_"+t.ID.String(), "orchestrator queue full")
		}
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
	// Run as the task's workspace and, when known, as the person who
	// launched it: tools then see exactly what that person may see (their
	// private memory plus the workspace's), and RLS scopes every query.
	ctx = postgres.WithOrgID(ctx, orgID)
	if t.UserID != nil {
		ctx = memoryDom.WithViewer(ctx, *t.UserID)
	}
	// Record who serves the run's model calls: a run served entirely by the
	// workspace's own AI accounts isn't charged credits.
	ctx, served := aiProviders.TrackServed(ctx)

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
		o.settleBilling(ctx, orgID, t, false, served)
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
	o.applyProposals(ctx, t)
	_ = o.repo.SaveTask(ctx, t)

	// Meter successful runs' cost (micro-dollars) for billing/usage.
	if o.meter != nil && t.Status == domain.StatusSucceeded {
		o.meter.Record(ctx, orgID.String(), "agent_cost_micro", int64(t.Cost*1e6))
	}
	o.settleBilling(ctx, orgID, t, t.Status == domain.StatusSucceeded, served)

	o.recordExecution(ctx, orgID, agent, t, retries)
}

// settleBilling closes out the coin reserve taken in submit(): a failed run
// is refunded in full ("a failed operation is not charged," ADR-014); a
// succeeded run is charged the difference between its actual cost and the
// reserve, if any (the reserve is already the floor, so this only ever adds
// — never refunds — on success). Both use the same idempotency key regardless
// of which branch runs, so a re-delivered job can never double-settle.
func (o *Orchestrator) settleBilling(ctx context.Context, orgID uuid.UUID, t *domain.Task, succeeded bool, served *aiProviders.Served) {
	if o.billing == nil {
		return
	}
	key := "agent_settle_" + t.ID.String()
	if succeeded && served.OwnOnly() {
		_ = o.billing.Refund(ctx, orgID, agentRunReserveCoins, key, "agent run served by your AI account — no credits charged")
		return
	}
	if !succeeded {
		if err := o.billing.Refund(ctx, orgID, agentRunReserveCoins, key, "agent run failed — reserve refunded"); err != nil {
			slog.Warn("orchestrator: failed to refund a failed agent run's reserve", "task_id", t.ID, "error", err)
		}
		return
	}
	actualCoins := int64(t.Cost * agentRunMarginMultiplier * 100) // $ * margin -> coins (1 coin = $0.01)
	if actualCoins < agentRunReserveCoins {
		actualCoins = agentRunReserveCoins
	}
	if extra := actualCoins - agentRunReserveCoins; extra > 0 {
		_ = o.billing.Debit(ctx, orgID, extra, key, "agent run settled")
	}
}

// applyProposals hands a governed task's proposed actions to the sink and
// records each outcome in the task output. Ungoverned tasks can't act: any
// proposals they emit are dropped and reported as such.
func (o *Orchestrator) applyProposals(ctx context.Context, t *domain.Task) {
	if t.Status != domain.StatusSucceeded || len(t.Outputs) == 0 {
		return
	}
	var out map[string]json.RawMessage
	if json.Unmarshal(t.Outputs, &out) != nil {
		return
	}
	raw, ok := out["proposed_actions"]
	if !ok {
		return
	}
	var proposals []domain.ActionProposal
	if json.Unmarshal(raw, &proposals) != nil || len(proposals) == 0 {
		return
	}
	var outcomes []domain.ProposalOutcome
	if t.AgentDefinitionID == nil || o.sink == nil {
		for _, p := range proposals {
			outcomes = append(outcomes, domain.ProposalOutcome{Tool: p.ConnectorKey + ":" + p.Action, Status: "denied", Reason: "only governed agents can act"})
		}
	} else {
		outcomes = o.sink.HandleProposals(ctx, t, proposals)
	}
	if b, err := json.Marshal(outcomes); err == nil {
		out["action_outcomes"] = b
		if merged, err := json.Marshal(out); err == nil {
			t.Outputs = merged
		}
	}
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
