package application

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"company-brain/api/internal/agent/domain"
	"company-brain/api/internal/infrastructure/database/postgres"
	memoryApp "company-brain/api/internal/intelligence/memory/application"
	memoryDom "company-brain/api/internal/intelligence/memory/domain"
	reflectionApp "company-brain/api/internal/intelligence/reflection"
	"company-brain/api/internal/observability/tracing"
	"github.com/google/uuid"
)

// PolicyEnforcer is the governance gate a workflow step must clear before an
// agent executes. It mirrors the policy PEP's Enforce signature; a non-nil
// error means the action is denied and the step must not run. Kept as an
// interface so the agent package does not depend on the policy package.
type PolicyEnforcer interface {
	Enforce(ctx context.Context, orgID, userID uuid.UUID, userRole, location, classification, action, payload string) (string, error)
}

// OutcomePublisher publishes a workflow outcome event (Workflow.Completed /
// Workflow.Failed) that the learning loop consumes. A narrow interface so the
// agent package takes no dependency on the events package (H3.1).
type OutcomePublisher interface {
	PublishOutcome(ctx context.Context, eventType string, orgID uuid.UUID, payload map[string]interface{})
}

type WorkflowEngine struct {
	repo       domain.Repository
	registry   *AgentRegistry
	memory     *memoryApp.MemoryEngine
	reflection *reflectionApp.ReflectionEngine
	enforcer   PolicyEnforcer
	publisher  OutcomePublisher
	meter      Meter
	approvals  StepApprovals
	governed   GovernedAgents
	sink       ProposalSink
	mu         sync.Mutex
}

// SetOutcomePublisher wires the learning-loop event publisher.
func (e *WorkflowEngine) SetOutcomePublisher(p OutcomePublisher) { e.publisher = p }

// SetMeter enables usage metering of workflow run submissions.
func (e *WorkflowEngine) SetMeter(m Meter) { e.meter = m }

func (e *WorkflowEngine) publishOutcome(ctx context.Context, eventType string, run *domain.WorkflowRun) {
	if e.publisher == nil {
		return
	}
	e.publisher.PublishOutcome(ctx, eventType, run.OrgID, map[string]interface{}{
		"workflow_run_id": run.ID.String(),
		"goal":            "workflow:" + run.ID.String(),
		"agent_name":      "workflow-engine",
	})
}

func NewWorkflowEngine(repo domain.Repository, registry *AgentRegistry, memory *memoryApp.MemoryEngine) *WorkflowEngine {
	return &WorkflowEngine{
		repo:     repo,
		registry: registry,
		memory:   memory,
	}
}

func (e *WorkflowEngine) SetReflectionEngine(re *reflectionApp.ReflectionEngine) {
	e.reflection = re
}

// SetPolicyEnforcer wires mandatory governance into step execution. When set,
// every non-approval step is evaluated by the PEP before its agent runs.
func (e *WorkflowEngine) SetPolicyEnforcer(pe PolicyEnforcer) {
	e.enforcer = pe
}

// RecoverInFlightRuns re-drives workflow runs left in Running state by a
// crash (H2.3). Steps that were mid-execution (StepRunning) when the process
// died are orphaned — no goroutine will ever complete them — so they are
// reset to Pending for re-execution, and the DAG scheduler is re-triggered.
// Returns the number of runs recovered. Agents should be idempotent; a step
// may run again after a crash.
func (e *WorkflowEngine) RecoverInFlightRuns(ctx context.Context) (int, error) {
	runs, err := e.repo.ListRunsByStatus(ctx, domain.RunRunning)
	if err != nil {
		return 0, err
	}
	for _, run := range runs {
		steps, errSteps := e.repo.ListSteps(ctx, run.ID)
		if errSteps != nil {
			continue
		}
		for _, s := range steps {
			if s.Status == domain.StepRunning || s.Status == domain.StepRetrying {
				s.Status = domain.StepPending
				s.UpdatedAt = time.Now()
				_ = e.repo.SaveStep(ctx, s)
			}
		}
		go e.executeRun(run.ID) // #nosec G118 -- detached background work intentionally outlives the request
	}
	return len(runs), nil
}

func (e *WorkflowEngine) SubmitRun(ctx context.Context, orgID uuid.UUID, versionID uuid.UUID, initialCtx map[string]interface{}, triggerSource map[string]interface{}) (*domain.WorkflowRun, error) {
	if initialCtx == nil {
		initialCtx = map[string]interface{}{} // nil marshals to JSON null, which poisons the context accumulator
	}
	ctxBytes, _ := json.Marshal(initialCtx)
	triggerBytes, _ := json.Marshal(triggerSource)

	run := &domain.WorkflowRun{
		ID:                uuid.New(),
		OrgID:             orgID,
		WorkflowVersionID: versionID,
		Status:            domain.RunRunning,
		Context:           ctxBytes,
		TriggerSource:     triggerBytes,
		DelegationGraph:   json.RawMessage("{}"),
		CreatedAt:         time.Now(),
		UpdatedAt:         time.Now(),
	}

	if err := e.repo.SaveRun(ctx, run); err != nil {
		return nil, err
	}

	if e.meter != nil {
		e.meter.Record(ctx, orgID.String(), "workflow_run", 1)
	}

	// Scaffold steps from the version definition:
	// { "steps": [ { "node_id", "agent_name", "goal", "depends_on": [], "max_retries" } ] }
	// Without this, every run "succeeded" with zero steps — the engine
	// executed nothing (found during P5).
	version, err := e.repo.GetVersionByID(ctx, versionID)
	if err != nil {
		return nil, fmt.Errorf("workflow version not found: %w", err)
	}
	var def struct {
		Steps []struct {
			NodeID     string   `json:"node_id"`
			AgentName  string   `json:"agent_name"`
			Goal       string   `json:"goal"`
			DependsOn  []string `json:"depends_on"`
			MaxRetries int      `json:"max_retries"`
		} `json:"steps"`
	}
	if err := json.Unmarshal(version.Definition, &def); err != nil {
		return nil, fmt.Errorf("invalid workflow definition: %w", err)
	}
	if len(def.Steps) == 0 {
		return nil, fmt.Errorf("workflow definition has no steps")
	}
	for i, sd := range def.Steps {
		maxRetries := sd.MaxRetries
		if maxRetries <= 0 {
			maxRetries = 2
		}
		step := &domain.WorkflowStep{
			ID:           uuid.New(),
			RunID:        run.ID,
			NodeID:       sd.NodeID,
			AgentName:    sd.AgentName,
			Goal:         sd.Goal,
			RuntimeInput: ctxBytes,
			Status:       domain.StepPending,
			DependsOn:    sd.DependsOn,
			StepOrder:    i,
			MaxRetries:   maxRetries,
			CreatedAt:    time.Now(),
			UpdatedAt:    time.Now(),
		}
		if err := e.repo.SaveStep(ctx, step); err != nil {
			return nil, fmt.Errorf("scaffold step %s: %w", sd.NodeID, err)
		}
	}

	// Async execute
	go e.executeRun(run.ID) // #nosec G118 -- detached background work intentionally outlives the request

	return run, nil
}

// claimStep atomically transitions a step from Pending to Running. Several
// scheduler loops can be live for one run at once — SubmitRun spawns one and
// every completed step spawns another — and each spawns executeStep for every
// schedulable Pending step it sees. Without a claim the same step could run
// its agent twice, and a stale executor could flip an already-Succeeded step
// back to Running. Returns nil when the step is already claimed or gone.
func (e *WorkflowEngine) claimStep(ctx context.Context, stepID uuid.UUID) *domain.WorkflowStep {
	e.mu.Lock()
	defer e.mu.Unlock()
	s, err := e.repo.GetStep(ctx, stepID)
	if err != nil || s == nil || s.Status != domain.StepPending {
		return nil
	}
	s.Status = domain.StepRunning
	s.UpdatedAt = time.Now()
	if errSave := e.repo.SaveStep(ctx, s); errSave != nil {
		return nil
	}
	return s
}

// transitionRun moves a run to the given status unless another scheduler
// loop already settled it in a terminal state. Re-reading under the engine
// mutex makes the terminal transition exactly-once, so outcome events,
// memory summaries, and reflections are not emitted twice per run.
func (e *WorkflowEngine) transitionRun(ctx context.Context, runID uuid.UUID, status domain.WorkflowRunStatus) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	current, err := e.repo.GetRunByID(ctx, runID)
	if err != nil || current == nil {
		return false
	}
	if current.Status == domain.RunSucceeded || current.Status == domain.RunFailed {
		return false
	}
	current.Status = status
	current.UpdatedAt = time.Now()
	return e.repo.SaveRun(ctx, current) == nil
}

func (e *WorkflowEngine) executeRun(runID uuid.UUID) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	run, err := e.repo.GetRunByID(ctx, runID)
	if err != nil {
		// Attempt with dummy org id or resolve
		return
	}

	steps, errSteps := e.repo.ListSteps(ctx, runID)
	if errSteps != nil || len(steps) == 0 {
		// No steps defined. Mark succeeded and exit
		run.Status = domain.RunSucceeded
		_ = e.repo.SaveRun(ctx, run)
		return
	}

	// Execution DAG loop
	for {
		run, err = e.repo.GetRun(ctx, run.OrgID, runID)
		if err != nil || run.Status == domain.RunFailed || run.Status == domain.RunSucceeded || run.Status == domain.RunSuspended {
			return
		}

		steps, _ = e.repo.ListSteps(ctx, runID)
		allSucceeded := true
		anyFailed := false
		anyRunningOrPending := false

		for _, s := range steps {
			if s.Status == domain.StepFailed {
				anyFailed = true
				break
			}
			if s.Status == domain.StepPending {
				// Check dependencies
				depsSatisfied := true
				for _, depNode := range s.DependsOn {
					depStep, errDep := e.repo.GetStepByNode(ctx, runID, depNode)
					if errDep != nil || depStep.Status != domain.StepSucceeded {
						depsSatisfied = false
						break
					}
				}

				if depsSatisfied {
					anyRunningOrPending = true
					allSucceeded = false
					go e.executeStep(runID, s.ID)
				} else {
					anyRunningOrPending = true
					allSucceeded = false
				}
			} else if s.Status == domain.StepRunning || s.Status == domain.StepRetrying {
				anyRunningOrPending = true
				allSucceeded = false
			} else if s.Status == domain.StepSuspended {
				// Workflow must suspend
				e.transitionRun(ctx, runID, domain.RunSuspended)
				return
			}
		}

		if anyFailed {
			if e.transitionRun(ctx, runID, domain.RunFailed) {
				e.publishOutcome(ctx, "Workflow.Failed", run)
			}
			return
		}

		if allSucceeded {
			if !e.transitionRun(ctx, runID, domain.RunSucceeded) {
				// Another scheduler loop already settled the run and emitted
				// its outcome; don't publish or reflect a second time.
				return
			}
			e.publishOutcome(ctx, "Workflow.Completed", run)

			// Write workflow completed memory summary to long-term memory
			summaryContent := map[string]interface{}{
				"workflow_run_id": run.ID.String(),
				"status":          "Completed",
				"timestamp":       time.Now().Format(time.RFC3339),
				"message":         "Workflow run completed successfully. Steps executed without error.",
			}
			summaryBytes, _ := json.Marshal(summaryContent)

			_ = e.memory.Observe(ctx, run.OrgID, memoryDom.LayerLongTerm, "workflow_summary_"+run.ID.String(), summaryBytes, memoryDom.Provenance{
				Reason: "Workflow completed",
			})

			if e.reflection != nil {
				_, _ = e.reflection.Reflect(ctx, run.OrgID, run.ID)
			}
			return
		}

		if !anyRunningOrPending {
			// Deadlock or no steps executing
			return
		}

		time.Sleep(100 * time.Millisecond)
	}
}

func (e *WorkflowEngine) executeStep(runID uuid.UUID, stepID uuid.UUID) {
	ctx := context.Background()
	ctx, span := tracing.Start(ctx, "workflow.step")
	defer span.End()
	s := e.claimStep(ctx, stepID)
	if s == nil {
		return
	}

	// If Step is HumanApproval, suspend step and run, and file the gate in
	// the approval system (who may approve, until when, what they see).
	if s.AgentName == "HumanApproval" {
		s.Status = domain.StepSuspended
		s.UpdatedAt = time.Now()
		if e.approvals != nil {
			if run, errRun := e.repo.GetRunByID(ctx, s.RunID); errRun == nil && run != nil {
				if ap, errAp := e.openStepApproval(ctx, run, s); errAp == nil {
					s.ApprovalID = &ap.ID
				} else {
					s.Status = domain.StepFailed
					s.ErrorMsg = "could not open approval: " + errAp.Error()
				}
			}
		}
		_ = e.repo.SaveStep(ctx, s)

		// Re-trigger graph execution to transition run state to suspended
		go e.executeRun(runID)
		return
	}

	runtimeName := s.AgentName
	var govID *uuid.UUID
	var govVersion *int
	if id, ok := GovernedDefinitionID(s.AgentName); ok {
		if e.governed == nil {
			s.Status = domain.StepFailed
			s.ErrorMsg = "workspace agents aren't available to workflows on this server"
			_ = e.repo.SaveStep(ctx, s)
			go e.executeRun(runID)
			return
		}
		orgForAgent := uuid.Nil
		if run, errRun := e.repo.GetRunByID(ctx, s.RunID); errRun == nil && run != nil {
			orgForAgent = run.OrgID
		}
		runtime, version, errDef := e.governed.Current(ctx, orgForAgent, id)
		if errDef != nil {
			s.Status = domain.StepFailed
			s.ErrorMsg = "agent unavailable: " + errDef.Error()
			_ = e.repo.SaveStep(ctx, s)
			go e.executeRun(runID)
			return
		}
		runtimeName, govID, govVersion = runtime, &id, &version
	}
	agent, errAgent := e.registry.Get(runtimeName)
	if errAgent != nil {
		s.Status = domain.StepFailed
		s.ErrorMsg = errAgent.Error()
		_ = e.repo.SaveStep(ctx, s)
		return
	}

	// Mandatory governance: every step clears the policy engine before its
	// agent runs. A Deny decision halts the step (H1.6 — governance is no
	// longer opt-in; it sits athwart the execution path, not beside it).
	if e.enforcer != nil {
		orgID := uuid.Nil
		if run, errRun := e.repo.GetRunByID(ctx, s.RunID); errRun == nil && run != nil {
			orgID = run.OrgID
		}
		payload := string(s.RuntimeInput)
		if _, errPolicy := e.enforcer.Enforce(ctx, orgID, uuid.Nil, "System", "", "", "workflow.step:"+s.AgentName, payload); errPolicy != nil {
			s.Status = domain.StepFailed
			s.ErrorMsg = "blocked by governance policy: " + errPolicy.Error()
			s.UpdatedAt = time.Now()
			_ = e.repo.SaveStep(ctx, s)
			go e.executeRun(runID)
			return
		}
	}

	// Execution loop with Retry support
	maxRetries := s.MaxRetries
	if maxRetries <= 0 {
		maxRetries = 1
	}

	startTime := time.Now()
	var result *domain.TaskResult
	var execErr error

	for s.RetryCount < maxRetries {
		if s.RetryCount > 0 {
			s.Status = domain.StepRetrying
			_ = e.repo.SaveStep(ctx, s)
			time.Sleep(50 * time.Millisecond) // backoff sleep
		}

		// Agents receive the run's LIVE context (accumulated step outputs
		// keyed nodeID_field) merged over the static runtime input, and the
		// real org — uuid.Nil starved every agent of tenant scope.
		taskInputs := s.RuntimeInput
		taskOrg := uuid.Nil
		var taskUser *uuid.UUID
		if run, errRun := e.repo.GetRunByID(ctx, s.RunID); errRun == nil && run != nil {
			taskOrg = run.OrgID
			taskUser = triggeredBy(run)
			if len(run.Context) > 0 && string(run.Context) != "{}" {
				taskInputs = run.Context
			}
		}
		task := &domain.Task{
			ID:        s.ID,
			OrgID:     taskOrg,
			Goal:      s.Goal,
			Inputs:    taskInputs,
			CreatedAt: time.Now(),
		}
		task.UserID, task.AgentDefinitionID, task.AgentVersion, task.AgentName = taskUser, govID, govVersion, runtimeName
		if taskOrg != uuid.Nil {
			ctx = postgres.WithOrgID(ctx, taskOrg)
		}

		result, execErr = agent.Execute(ctx, task)
		if execErr == nil && result != nil && result.Status == domain.StatusSucceeded && govID != nil {
			e.applyStepProposals(ctx, task, result)
		}
		if execErr == nil && result.Status == domain.StatusSucceeded {
			break
		}

		s.RetryCount++
	}

	duration := time.Since(startTime)

	if execErr != nil || (result != nil && result.Status == domain.StatusFailed) {
		s.Status = domain.StepFailed
		if execErr != nil {
			s.ErrorMsg = execErr.Error()
		} else {
			s.ErrorMsg = result.ErrorMsg
		}
		s.DurationMS = int(duration.Milliseconds())
		_ = e.repo.SaveStep(ctx, s)
		return
	}

	s.Status = domain.StepSucceeded
	s.RuntimeOutput = result.Outputs
	s.DurationMS = result.DurationMS
	if s.DurationMS == 0 {
		s.DurationMS = int(duration.Milliseconds())
	}
	s.Cost = result.Cost
	s.UpdatedAt = time.Now()
	_ = e.repo.SaveStep(ctx, s)

	// Update global Workflow Context with step output
	// Merges output key-value map into context JSON.
	// GetRunByID, NOT GetRun(uuid.Nil, …): the org-filtered lookup with a
	// nil org matched nothing, so outputs never reached the context and
	// every dependent step starved (found during the first G5 run).
	run, errRun := e.repo.GetRunByID(ctx, runID)
	if errRun == nil {
		var currentCtx map[string]interface{}
		_ = json.Unmarshal(run.Context, &currentCtx)
		if currentCtx == nil {
			currentCtx = make(map[string]interface{})
		}

		var stepOutput map[string]interface{}
		_ = json.Unmarshal(s.RuntimeOutput, &stepOutput)
		for k, v := range stepOutput {
			currentCtx[s.NodeID+"_"+k] = v
		}

		ctxBytes, _ := json.Marshal(currentCtx)
		run.Context = ctxBytes
		_ = e.repo.SaveRun(ctx, run)
	}

	// Trigger execution loop again for next parallel steps
	go e.executeRun(runID)
}

// ApproveStep resumes a suspended gate without the approval system (used when
// approvals aren't configured). Scoped to the caller's workspace.
func (e *WorkflowEngine) ApproveStep(ctx context.Context, orgID uuid.UUID, stepID uuid.UUID) error {
	s, _, err := e.stepInOrg(ctx, orgID, stepID)
	if err != nil {
		return err
	}
	return e.resumeStep(ctx, orgID, s, json.RawMessage(`{"approved":true}`))
}

func (e *WorkflowEngine) CancelRun(ctx context.Context, orgID uuid.UUID, runID uuid.UUID) error {
	run, err := e.repo.GetRun(ctx, orgID, runID)
	if err != nil {
		return err
	}

	run.Status = domain.RunFailed
	run.UpdatedAt = time.Now()
	return e.repo.SaveRun(ctx, run)
}

func (e *WorkflowEngine) ResumeRun(ctx context.Context, orgID uuid.UUID, runID uuid.UUID) error {
	run, err := e.repo.GetRun(ctx, orgID, runID)
	if err != nil {
		return err
	}

	if run.Status != domain.RunFailed {
		return fmt.Errorf("workflow is not failed")
	}

	// Set failed steps back to pending and restart
	steps, _ := e.repo.ListSteps(ctx, runID)
	for _, s := range steps {
		if s.Status == domain.StepFailed {
			s.Status = domain.StepPending
			s.RetryCount = 0
			_ = e.repo.SaveStep(ctx, s)
		}
	}

	run.Status = domain.RunRunning
	run.UpdatedAt = time.Now()
	if errSave := e.repo.SaveRun(ctx, run); errSave != nil {
		return errSave
	}

	go e.executeRun(runID) // #nosec G118 -- detached background work intentionally outlives the request
	return nil
}

func (e *WorkflowEngine) GetRepo() domain.Repository {
	return e.repo
}
