package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"company-brain/api/internal/agent/domain"
	"company-brain/api/internal/approvals"
	"company-brain/api/internal/governance/actionpolicy"

	"github.com/google/uuid"
)

// StepApprovals is the approval system as the workflow engine uses it.
type StepApprovals interface {
	Request(ctx context.Context, req approvals.Request) (*approvals.Approval, error)
	Decide(ctx context.Context, orgID, id, userID uuid.UUID, role string, approve bool, note string) (*approvals.Result, error)
}

// SetApprovals routes HumanApproval gates through the approval system.
func (e *WorkflowEngine) SetApprovals(a StepApprovals) { e.approvals = a }

// Step errors.
var (
	ErrStepNotFound     = errors.New("workflow step not found")
	ErrStepNotSuspended = errors.New("step is not waiting for approval")
)

// gateConfig is what a HumanApproval node may declare in its inputs.
type gateConfig struct {
	Risk          string   `json:"risk"`
	ApproverRoles []string `json:"approver_roles"`
	TTLMinutes    int      `json:"approval_ttl_minutes"`
	Title         string   `json:"title"`
}

// maxEvidenceBytes bounds the run context copied into an approval.
const maxEvidenceBytes = 32 << 10

// openStepApproval files the gate in /approvals. Approver roles, risk and
// expiry come from the node (defaults: owner/admin, medium, 24h); nothing
// about who may approve is left to an agent.
func (e *WorkflowEngine) openStepApproval(ctx context.Context, run *domain.WorkflowRun, s *domain.WorkflowStep) (*approvals.Approval, error) {
	var cfg gateConfig
	_ = json.Unmarshal(s.RuntimeInput, &cfg)
	risk := actionpolicy.Risk(cfg.Risk)
	if !risk.Valid() {
		risk = actionpolicy.RiskMedium
	}
	roles := []string{}
	for _, r := range cfg.ApproverRoles {
		if r == actionpolicy.RoleOwner || r == actionpolicy.RoleSuperAdmin || r == actionpolicy.RoleAdmin || r == actionpolicy.RoleMember {
			roles = append(roles, r)
		}
	}
	if len(roles) == 0 {
		roles = []string{actionpolicy.RoleOwner, actionpolicy.RoleAdmin}
	}
	ttl := actionpolicy.DefaultTTL
	if cfg.TTLMinutes >= 5 && cfg.TTLMinutes <= 7*24*60 {
		ttl = time.Duration(cfg.TTLMinutes) * time.Minute
	}
	title := cfg.Title
	if title == "" {
		title = s.Goal
	}
	if title == "" {
		title = "Workflow step " + s.NodeID
	}
	evidence := run.Context
	if len(evidence) > maxEvidenceBytes {
		evidence = json.RawMessage(`{"note":"run context too large to show; open the run for details"}`)
	}
	payload, _ := json.Marshal(map[string]any{
		"workflow_run_id": run.ID, "node": s.NodeID, "goal": s.Goal, "context": json.RawMessage(orEmptyObject(evidence)),
	})
	return e.approvals.Request(ctx, approvals.Request{
		OrgID: run.OrgID, SubjectType: approvals.SubjectWorkflowStep, SubjectID: s.ID,
		Title: title, RequestedByKind: actionpolicy.KindWorkflow,
		Reason: "This workflow pauses here until someone with authority approves.", Payload: payload,
		Decision: actionpolicy.Decision{
			Outcome: actionpolicy.Approve, Risk: risk, TTL: ttl, ApproverRoles: roles,
			Reason: "workflow approval gate",
		},
	})
}

func orEmptyObject(b json.RawMessage) json.RawMessage {
	if len(b) == 0 {
		return json.RawMessage(`{}`)
	}
	return b
}

// stepInOrg loads a step and its run, refusing steps from other workspaces.
func (e *WorkflowEngine) stepInOrg(ctx context.Context, orgID, stepID uuid.UUID) (*domain.WorkflowStep, *domain.WorkflowRun, error) {
	s, err := e.repo.GetStep(ctx, stepID)
	if err != nil || s == nil {
		return nil, nil, ErrStepNotFound
	}
	run, err := e.repo.GetRunByID(ctx, s.RunID)
	if err != nil || run == nil || run.OrgID != orgID {
		return nil, nil, ErrStepNotFound
	}
	return s, run, nil
}

// DecideStep approves or rejects a suspended gate on behalf of a member.
func (e *WorkflowEngine) DecideStep(ctx context.Context, orgID, stepID, userID uuid.UUID, role string, approve bool, note string) (*approvals.Result, error) {
	if e.approvals == nil {
		return nil, fmt.Errorf("approvals are not configured")
	}
	s, run, err := e.stepInOrg(ctx, orgID, stepID)
	if err != nil {
		return nil, err
	}
	if s.Status != domain.StepSuspended {
		return nil, ErrStepNotSuspended
	}
	if s.ApprovalID == nil {
		// Suspended before approvals existed.
		ap, err := e.openStepApproval(ctx, run, s)
		if err != nil {
			return nil, err
		}
		s.ApprovalID = &ap.ID
		_ = e.repo.SaveStep(ctx, s)
	}
	return e.approvals.Decide(ctx, orgID, *s.ApprovalID, userID, role, approve, note)
}

// --- approvals.SubjectHandler ---

func (e *WorkflowEngine) OnApproved(ctx context.Context, ap *approvals.Approval, decidedBy uuid.UUID) error {
	s, _, err := e.stepInOrg(ctx, ap.OrgID, ap.SubjectID)
	if err != nil {
		return err
	}
	out, _ := json.Marshal(map[string]any{"approved": true, "approver": decidedBy, "approval_id": ap.ID})
	return e.resumeStep(ctx, ap.OrgID, s, out)
}

func (e *WorkflowEngine) OnRejected(ctx context.Context, ap *approvals.Approval, decidedBy uuid.UUID) error {
	msg := "rejected by approver"
	if ap.DecisionNote != "" {
		msg += ": " + ap.DecisionNote
	}
	return e.failGate(ctx, ap, msg)
}

func (e *WorkflowEngine) OnExpired(ctx context.Context, ap *approvals.Approval) error {
	return e.failGate(ctx, ap, "approval expired before anyone decided")
}

func (e *WorkflowEngine) failGate(ctx context.Context, ap *approvals.Approval, msg string) error {
	s, _, err := e.stepInOrg(ctx, ap.OrgID, ap.SubjectID)
	if err != nil {
		return err
	}
	if s.Status != domain.StepSuspended {
		return nil
	}
	s.Status = domain.StepFailed
	s.ErrorMsg = msg
	s.UpdatedAt = time.Now()
	if err := e.repo.SaveStep(ctx, s); err != nil {
		return err
	}
	// Let the scheduler settle the run (a failed gate fails the run).
	if run, err := e.repo.GetRunByID(ctx, s.RunID); err == nil && run.Status == domain.RunSuspended {
		run.Status = domain.RunRunning
		_ = e.repo.SaveRun(ctx, run)
	}
	go e.executeRun(s.RunID) // #nosec G118 -- detached background work intentionally outlives the request
	return nil
}

// resumeStep marks a gate approved and restarts the run.
func (e *WorkflowEngine) resumeStep(ctx context.Context, orgID uuid.UUID, s *domain.WorkflowStep, output json.RawMessage) error {
	if s.Status != domain.StepSuspended {
		return fmt.Errorf("%w: status=%s", ErrStepNotSuspended, s.Status)
	}
	s.Status = domain.StepSucceeded
	s.RuntimeOutput = output
	s.UpdatedAt = time.Now()
	if err := e.repo.SaveStep(ctx, s); err != nil {
		return err
	}
	if run, err := e.repo.GetRun(ctx, orgID, s.RunID); err == nil {
		run.Status = domain.RunRunning
		_ = e.repo.SaveRun(ctx, run)
	}
	go e.executeRun(s.RunID) // #nosec G118 -- detached background work intentionally outlives the request
	return nil
}
