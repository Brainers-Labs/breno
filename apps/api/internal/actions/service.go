package actions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"company-brain/api/internal/approvals"
	"company-brain/api/internal/governance/actionpolicy"
	"company-brain/api/internal/workspace"

	"github.com/google/uuid"
)

// RoleResolver returns a member's role in a workspace ("" when not a member).
type RoleResolver interface {
	MemberRole(ctx context.Context, userID, workspaceID uuid.UUID) (string, error)
}

// LabelEnforcer checks sensitivity grants before execution.
type LabelEnforcer interface {
	EnforceRead(ctx context.Context, workspaceID, actorID uuid.UUID, roleIDs []uuid.UUID, resourceSensitivity string) error
}

// AuditWriter writes action audit_logs entries.
type AuditWriter interface {
	WriteAudit(ctx context.Context, workspaceID, actorID uuid.UUID, action, resourceID, outcome string, details map[string]any) error
}

// ApprovalGateway is the approval system (approvals.Service).
type ApprovalGateway interface {
	Request(ctx context.Context, req approvals.Request) (*approvals.Approval, error)
	Decide(ctx context.Context, orgID, id, userID uuid.UUID, role string, approve bool, note string) (*approvals.Result, error)
	Cancel(ctx context.Context, orgID, id uuid.UUID) error
	Get(ctx context.Context, orgID, id uuid.UUID) (*approvals.Approval, error)
}

// ApprovalNotifier tells people an action is waiting for them.
type ApprovalNotifier interface {
	ApprovalNeeded(ctx context.Context, a *Action, ap *approvals.Approval) error
}

// Billing charges the coin wallet for an executed connector action
// (ADR-014: 1 coin per outcome). Narrow interface (satisfied structurally
// by *billing.Service) so this package takes no dependency on billing.
type Billing interface {
	Debit(ctx context.Context, orgID uuid.UUID, coins int64, idempotencyKey, reason string) error
}

// connectorActionCoins is ADR-014's flat per-outcome price for an executed
// connector action.
const connectorActionCoins = 1

// Service is the Actions domain service: every connector write goes through
// the registry (risk), actionpolicy.Decide (authority) and, when the policy
// says so, the approval system — never through a model's say-so.
type Service struct {
	repo          Repository
	roles         RoleResolver
	labelEnforcer LabelEnforcer
	audit         AuditWriter
	approvals     ApprovalGateway
	notifier      ApprovalNotifier
	draftSvc      *DraftService
	executors     map[string]ActionExecutor
	bindings      map[string]connectorBinding
	connections   ConnectionSource
	nangoConns    NangoConnections
	nangoProxy    NangoProxy
	mcp           MCPTools
	now           func() time.Time
	log           *slog.Logger
	billing       Billing
}

// SetBilling wires coin charging for executed actions — safe to never call
// (billing stays off, same as every other optional integration in this
// codebase).
func (s *Service) SetBilling(b Billing) { s.billing = b }

func NewService(repo Repository, roles RoleResolver, labelEnf LabelEnforcer, audit AuditWriter, gw ApprovalGateway, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		repo:          repo,
		roles:         roles,
		labelEnforcer: labelEnf,
		audit:         audit,
		approvals:     gw,
		draftSvc:      NewDraftService(nil),
		executors:     make(map[string]ActionExecutor),
		now:           time.Now,
		log:           log,
	}
}

func (s *Service) SetDraftService(d *DraftService)                { s.draftSvc = d }
func (s *Service) SetNotifier(n ApprovalNotifier)                 { s.notifier = n }
func (s *Service) RegisterExecutor(key string, ex ActionExecutor) { s.executors[key] = ex }

// PrepareAction drafts a person's action with the LLM and waits for their
// confirmation like any other action they request.
func (s *Service) PrepareAction(ctx context.Context, ws workspace.Workspace, actorID uuid.UUID, roleIDs []uuid.UUID, connectorKey, actionName, prompt, contextContent string) (*Action, error) {
	if err := s.validateRequest(ws, actorID, connectorKey, actionName); err != nil {
		return nil, err
	}
	if _, _, err := s.checkRequest(ctx, ws.ID, actorID, connectorKey, actionName, nil); err != nil {
		return nil, err
	}
	var payload json.RawMessage
	var err error
	if s.draftSvc != nil {
		payload, err = s.draftSvc.GenerateDraft(ctx, connectorKey, actionName, prompt, contextContent)
	} else {
		payload, err = fallbackDraft(connectorKey, actionName, prompt, contextContent)
	}
	if err != nil {
		return nil, fmt.Errorf("prepare draft failed: %w", err)
	}
	return s.RequestAction(ctx, ws, actorID, roleIDs, connectorKey, actionName, payload)
}

// RequestAction records a person's own action. Policy makes them confirm it
// (and a second approver for critical steps) before it can run.
func (s *Service) RequestAction(ctx context.Context, ws workspace.Workspace, actorID uuid.UUID, _ []uuid.UUID, connectorKey, actionName string, payload json.RawMessage) (*Action, error) {
	if err := s.validateRequest(ws, actorID, connectorKey, actionName); err != nil {
		return nil, err
	}
	risk, role, err := s.checkRequest(ctx, ws.ID, actorID, connectorKey, actionName, payload)
	if err != nil {
		return nil, err
	}
	d := actionpolicy.Decide(actionpolicy.Input{
		Risk:      risk,
		Requester: actionpolicy.Requester{Kind: actionpolicy.KindUser, Role: role},
		Tool:      actionpolicy.ToolKey(connectorKey, actionName),
	})
	a := s.newAction(ws.ID, actorID, connectorKey, actionName, payload, risk)
	return s.admit(ctx, a, d, nil)
}

// AgentProposal is an action an agent wants to take on behalf of the person
// who launched it.
type AgentProposal struct {
	WorkspaceID       uuid.UUID
	LaunchedBy        uuid.UUID
	AgentDefinitionID uuid.UUID
	AgentVersion      int
	Policy            actionpolicy.AgentPolicy
	ConnectorKey      string
	ActionName        string
	Payload           json.RawMessage
	Reason            string
	Evidence          json.RawMessage
}

// ProposeAgentAction runs an agent's proposal through the agent's policy:
// allowed steps execute now, supervised ones wait in the approvals inbox,
// denied ones are recorded (and returned with ErrPolicyDenied).
func (s *Service) ProposeAgentAction(ctx context.Context, p AgentProposal) (*Action, error) {
	ws := workspace.Workspace{ID: p.WorkspaceID}
	if err := s.validateRequest(ws, p.LaunchedBy, p.ConnectorKey, p.ActionName); err != nil {
		return nil, err
	}
	risk, role, err := s.checkRequest(ctx, p.WorkspaceID, p.LaunchedBy, p.ConnectorKey, p.ActionName, p.Payload)
	if err != nil {
		return nil, err
	}
	policy := p.Policy
	d := actionpolicy.Decide(actionpolicy.Input{
		Risk:      risk,
		Requester: actionpolicy.Requester{Kind: actionpolicy.KindAgent, Role: role},
		Agent:     &policy,
		Tool:      actionpolicy.ToolKey(p.ConnectorKey, p.ActionName),
	})
	a := s.newAction(p.WorkspaceID, p.LaunchedBy, p.ConnectorKey, p.ActionName, p.Payload, risk)
	a.RequestedByKind = actionpolicy.KindAgent
	agentID, version := p.AgentDefinitionID, p.AgentVersion
	a.AgentDefinitionID, a.AgentVersion, a.Reason = &agentID, &version, p.Reason
	return s.admit(ctx, a, d, p.Evidence)
}

// admit stores a new action according to the policy decision.
func (s *Service) admit(ctx context.Context, a *Action, d actionpolicy.Decision, evidence json.RawMessage) (*Action, error) {
	details := s.details(a, &d)
	switch d.Outcome {
	case actionpolicy.Deny:
		a.Status = StatusDenied
		if err := s.repo.Create(ctx, a); err != nil {
			return nil, err
		}
		s.auditWrite(ctx, a.WorkspaceID, a.ActorID, "action.requested", a.ID.String(), "denied", details)
		return a, fmt.Errorf("%w: %s", ErrPolicyDenied, d.Reason)

	case actionpolicy.Allow:
		a.Status, a.LadderLevel = StatusApproved, 1
		now := s.now()
		a.ApprovedAt = &now
		if err := s.repo.Create(ctx, a); err != nil {
			return nil, err
		}
		s.auditWrite(ctx, a.WorkspaceID, a.ActorID, "action.requested", a.ID.String(), "success", details)
		if a.RequestedByKind == actionpolicy.KindAgent {
			// Policy authorized it; the system executes it.
			if _, _, err := s.execute(ctx, a, a.ActorID, nil); err != nil {
				return a, err
			}
		}
		return a, nil

	default:
		if s.approvals == nil {
			return nil, ErrApprovalsUnavailable
		}
		a.Status, a.LadderLevel = StatusRequiresApproval, 3
		if err := s.repo.Create(ctx, a); err != nil {
			return nil, err
		}
		requester := a.ActorID
		ap, err := s.approvals.Request(ctx, approvals.Request{
			OrgID: a.WorkspaceID, SubjectType: approvals.SubjectAction, SubjectID: a.ID,
			Title: a.Title(), RequestedBy: &requester, RequestedByKind: a.RequestedByKind,
			AgentDefinitionID: a.AgentDefinitionID, AgentVersion: a.AgentVersion,
			Reason: a.Reason, Payload: a.Payload, Evidence: evidence, Decision: d,
		})
		if err != nil {
			_ = s.repo.UpdateStatus(ctx, a.ID, StatusDenied, nil)
			return nil, fmt.Errorf("open approval: %w", err)
		}
		if err := s.repo.SetApproval(ctx, a.WorkspaceID, a.ID, ap.ID); err != nil {
			return nil, err
		}
		a.ApprovalID = &ap.ID
		details["approval_id"] = ap.ID
		s.auditWrite(ctx, a.WorkspaceID, a.ActorID, "action.requested", a.ID.String(), "success", details)
		s.log.Info("action waiting for approval", "action_id", a.ID, "approval_id", ap.ID, "risk", a.Risk, "kind", a.RequestedByKind)
		if s.notifier != nil {
			if err := s.notifier.ApprovalNeeded(ctx, a, ap); err != nil {
				s.log.Warn("approval notification failed", "action_id", a.ID, "error", err)
			}
		}
		return a, nil
	}
}

// Title is a short human label, e.g. "Slack · post".
func (a *Action) Title() string {
	verb := a.ActionName
	if len(verb) > len(a.ConnectorKey)+1 && verb[:len(a.ConnectorKey)+1] == a.ConnectorKey+"_" {
		verb = verb[len(a.ConnectorKey)+1:]
	}
	b := []byte(a.ConnectorKey)
	if len(b) > 0 && b[0] >= 'a' && b[0] <= 'z' {
		b[0] -= 'a' - 'A'
	}
	out := []byte(verb)
	for i := range out {
		if out[i] == '_' {
			out[i] = ' '
		}
	}
	return string(b) + " · " + string(out)
}

func (s *Service) newAction(wsID, actorID uuid.UUID, connectorKey, actionName string, payload json.RawMessage, risk actionpolicy.Risk) *Action {
	now := s.now()
	return &Action{
		ID: uuid.New(), WorkspaceID: wsID, ActorID: actorID, ConnectorKey: connectorKey, ActionName: actionName,
		Payload: payload, Status: StatusPending, Risk: string(risk), RequestedByKind: actionpolicy.KindUser,
		CreatedAt: now, UpdatedAt: now,
	}
}

func (s *Service) validateRequest(ws workspace.Workspace, actorID uuid.UUID, connectorKey, actionName string) error {
	if ws.ID == uuid.Nil {
		return ErrMissingWorkspace
	}
	if actorID == uuid.Nil {
		return ErrMissingActor
	}
	if connectorKey == "" || actionName == "" {
		return fmt.Errorf("connector_key and action_name required")
	}
	return nil
}

// checkRequest resolves the registered risk and the requester's role, and
// refuses unknown tools and non-members (audited).
func (s *Service) checkRequest(ctx context.Context, wsID, actorID uuid.UUID, connectorKey, actionName string, payload json.RawMessage) (actionpolicy.Risk, string, error) {
	risk, registered, err := s.toolRisk(ctx, wsID, connectorKey, actionName)
	if err != nil {
		return "", "", err
	}
	if !registered {
		s.auditWrite(ctx, wsID, actorID, "action.requested", "", "denied", map[string]any{"reason": "tool not in the registry", "tool": actionpolicy.ToolKey(connectorKey, actionName)})
		return "", "", ErrToolNotAllowedForWorkspace
	}
	role, err := s.memberRole(ctx, actorID, wsID)
	if err != nil {
		s.auditWrite(ctx, wsID, actorID, "action.requested", "", "denied", map[string]any{"reason": "not a member"})
		return "", "", err
	}
	return actionpolicy.Elevate(risk, extractSensitivity(payload)), role, nil
}

func (s *Service) memberRole(ctx context.Context, userID, wsID uuid.UUID) (string, error) {
	if s.roles == nil {
		return "", ErrNotMember
	}
	role, err := s.roles.MemberRole(ctx, userID, wsID)
	if err != nil {
		return "", err
	}
	if role == "" {
		return "", ErrNotMember
	}
	return role, nil
}

// ConfirmAction is the requester signing off their own action (the
// "Approve & send" button). Anyone else decides through /approvals.
func (s *Service) ConfirmAction(ctx context.Context, actionID, actorID uuid.UUID) (*Action, error) {
	a, role, err := s.requesterAction(ctx, actionID, actorID, "action.approved")
	if err != nil {
		return nil, err
	}
	apID, err := s.ensureApproval(ctx, a)
	if err != nil {
		return nil, err
	}
	res, err := s.approvals.Decide(ctx, a.WorkspaceID, apID, actorID, role, true, "")
	if err != nil {
		return nil, s.mapApprovalErr(err)
	}
	if res.SubjectError != "" {
		return nil, errors.New(res.SubjectError)
	}
	return s.repo.GetInOrg(ctx, a.WorkspaceID, a.ID)
}

// DenyAction withdraws the requester's own pending action.
func (s *Service) DenyAction(ctx context.Context, actionID, actorID uuid.UUID) (*Action, error) {
	a, _, err := s.requesterAction(ctx, actionID, actorID, "action.denied")
	if err != nil {
		return nil, err
	}
	if a.ApprovalID != nil && s.approvals != nil {
		if err := s.approvals.Cancel(ctx, a.WorkspaceID, *a.ApprovalID); err != nil && !errors.Is(err, approvals.ErrNotPending) {
			return nil, err
		}
	}
	if err := s.repo.UpdateStatus(ctx, a.ID, StatusDenied, nil); err != nil {
		return nil, err
	}
	a.Status = StatusDenied
	s.auditWrite(ctx, a.WorkspaceID, actorID, "action.denied", a.ID.String(), "success", s.details(a, nil))
	return a, nil
}

// requesterAction loads an undecided action for its requester.
func (s *Service) requesterAction(ctx context.Context, actionID, actorID uuid.UUID, act string) (*Action, string, error) {
	if actionID == uuid.Nil || actorID == uuid.Nil {
		return nil, "", fmt.Errorf("action_id and actor_id required")
	}
	a, err := s.repo.Get(ctx, actionID)
	if err != nil {
		return nil, "", ErrActionNotFound
	}
	if a.ActorID != actorID {
		s.auditWrite(ctx, a.WorkspaceID, actorID, act, actionID.String(), "denied", map[string]any{"reason": "not the requester"})
		return nil, "", ErrNotOwner
	}
	if !a.RequiresApproval() {
		return nil, "", ErrAlreadyDecided
	}
	role, err := s.memberRole(ctx, actorID, a.WorkspaceID)
	if err != nil {
		s.auditWrite(ctx, a.WorkspaceID, actorID, act, actionID.String(), "denied", map[string]any{"reason": "not a member"})
		return nil, "", err
	}
	return a, role, nil
}

// ensureApproval opens an approval for actions created before approvals
// existed (they only ever needed their requester's confirmation).
func (s *Service) ensureApproval(ctx context.Context, a *Action) (uuid.UUID, error) {
	if s.approvals == nil {
		return uuid.Nil, ErrApprovalsUnavailable
	}
	if a.ApprovalID != nil {
		return *a.ApprovalID, nil
	}
	risk := actionpolicy.Risk(a.Risk)
	if !risk.Valid() {
		risk = actionpolicy.RiskMedium
	}
	requester := a.ActorID
	ap, err := s.approvals.Request(ctx, approvals.Request{
		OrgID: a.WorkspaceID, SubjectType: approvals.SubjectAction, SubjectID: a.ID, Title: a.Title(),
		RequestedBy: &requester, RequestedByKind: actionpolicy.KindUser, Payload: a.Payload,
		Decision: actionpolicy.Decision{Outcome: actionpolicy.Approve, Risk: risk, Reason: "confirm before it runs", RequesterMayApprove: true, TTL: actionpolicy.DefaultTTL},
	})
	if err != nil {
		return uuid.Nil, err
	}
	if err := s.repo.SetApproval(ctx, a.WorkspaceID, a.ID, ap.ID); err != nil {
		return uuid.Nil, err
	}
	a.ApprovalID = &ap.ID
	return ap.ID, nil
}

func (s *Service) mapApprovalErr(err error) error {
	switch {
	case errors.Is(err, approvals.ErrExpired):
		return ErrApprovalExpired
	case errors.Is(err, approvals.ErrNotPending):
		return ErrAlreadyDecided
	case errors.Is(err, approvals.ErrNotEligible):
		return ErrNotOwner
	}
	return err
}

// ExecuteAction runs an approved action for its requester.
func (s *Service) ExecuteAction(ctx context.Context, actionID, actorID uuid.UUID, roleIDs []uuid.UUID) (*Action, json.RawMessage, error) {
	if actionID == uuid.Nil || actorID == uuid.Nil {
		return nil, nil, fmt.Errorf("action_id and actor_id required")
	}
	a, err := s.repo.Get(ctx, actionID)
	if err != nil {
		return nil, nil, ErrActionNotFound
	}
	if a.ActorID != actorID {
		s.auditWrite(ctx, a.WorkspaceID, actorID, "action.executed", a.ID.String(), "denied", map[string]any{"reason": "not the requester"})
		return nil, nil, ErrNotOwner
	}
	return s.execute(ctx, a, actorID, roleIDs)
}

// execute is the single path to a connector write. It re-checks everything
// at the moment of execution: approval still valid, requester still a
// member, tool still registered, sensitivity grants.
func (s *Service) execute(ctx context.Context, a *Action, actorID uuid.UUID, roleIDs []uuid.UUID) (*Action, json.RawMessage, error) {
	details := s.details(a, nil)
	deny := func(reason string, err error) (*Action, json.RawMessage, error) {
		details["reason"] = reason
		s.auditWrite(ctx, a.WorkspaceID, actorID, "action.executed", a.ID.String(), "denied", details)
		return nil, nil, err
	}
	if a.Status != StatusApproved {
		return nil, nil, ErrNotApproved
	}
	if a.ApprovalID != nil && s.approvals != nil {
		ap, err := s.approvals.Get(ctx, a.WorkspaceID, *a.ApprovalID)
		if err != nil || ap.Status != approvals.StatusApproved {
			return deny("approval missing or not approved", ErrNotApproved)
		}
		if !s.now().Before(ap.ExpiresAt) {
			_ = s.repo.UpdateStatus(ctx, a.ID, StatusExpired, nil)
			return deny("approval expired before execution", ErrApprovalExpired)
		}
		details["approved_by"] = ap.DecidedBy
		details["policy_decision"] = ap.PolicyDecision
	}
	if _, err := s.memberRole(ctx, actorID, a.WorkspaceID); err != nil {
		return deny("requester is no longer a member", err)
	}
	// Re-checked at execution: a tool disabled (or an MCP tool changed by
	// its server) after approval doesn't run.
	if _, ok, err := s.toolRisk(ctx, a.WorkspaceID, a.ConnectorKey, a.ActionName); err != nil || !ok {
		return deny("tool not in the registry", ErrToolNotAllowedForWorkspace)
	}
	if s.labelEnforcer != nil {
		if err := s.labelEnforcer.EnforceRead(ctx, a.WorkspaceID, actorID, roleIDs, extractSensitivity(a.Payload)); err != nil {
			return deny("sensitivity not granted", fmt.Errorf("sensitivity denied: %w", err))
		}
	}
	ex, err := s.executorFor(ctx, a.WorkspaceID, a.ConnectorKey)
	if err != nil {
		details["error"] = err.Error()
		s.auditWrite(ctx, a.WorkspaceID, actorID, "action.executed", a.ID.String(), "failure", details)
		return nil, nil, err
	}
	if !ex.SupportsAction(a.ActionName) {
		return nil, nil, fmt.Errorf("action %q not supported by %q", a.ActionName, a.ConnectorKey)
	}
	result, err := ex.ExecuteAction(withAction(ctx, a), a.WorkspaceID, actorID, a.ActionName, a.Payload)
	if err != nil {
		details["error"] = err.Error()
		s.auditWrite(ctx, a.WorkspaceID, actorID, "action.executed", a.ID.String(), "failure", details)
		return nil, nil, err
	}
	if err := s.repo.UpdateStatus(ctx, a.ID, StatusExecuted, result); err != nil {
		return nil, nil, err
	}
	a.Status, a.Result = StatusExecuted, result
	now := s.now()
	a.ExecutedAt = &now
	s.log.Info("action executed", "action_id", a.ID, "workspace_id", a.WorkspaceID, "actor_id", actorID, "kind", a.RequestedByKind)
	// Charge after success, best-effort: the action was already approved by
	// a person, so a billing hiccup must never undo or block work that
	// already went through — "approvals already granted still execute"
	// (ADR-014).
	if s.billing != nil {
		if err := s.billing.Debit(ctx, a.WorkspaceID, connectorActionCoins, "action_"+a.ID.String(), "connector action executed"); err != nil {
			s.log.Warn("actions: failed to charge for an executed action", "action_id", a.ID, "error", err)
		}
	}
	s.auditWrite(ctx, a.WorkspaceID, actorID, "action.executed", a.ID.String(), "success", details)
	return a, result, nil
}

// --- approvals.SubjectHandler ---

// OnApproved releases the action; an agent's action then runs right away
// (the policy authorized it and a person approved it).
func (s *Service) OnApproved(ctx context.Context, ap *approvals.Approval, decidedBy uuid.UUID) error {
	a, err := s.repo.GetInOrg(ctx, ap.OrgID, ap.SubjectID)
	if err != nil {
		return err
	}
	if !a.RequiresApproval() {
		return ErrAlreadyDecided
	}
	if err := s.repo.UpdateStatus(ctx, a.ID, StatusApproved, nil); err != nil {
		return err
	}
	a.Status = StatusApproved
	now := s.now()
	a.ApprovedAt = &now
	d := s.details(a, nil)
	d["approved_by"] = decidedBy
	s.auditWrite(ctx, a.WorkspaceID, decidedBy, "action.approved", a.ID.String(), "success", d)
	if a.RequestedByKind == actionpolicy.KindAgent {
		_, _, err = s.execute(ctx, a, a.ActorID, nil)
		return err
	}
	return nil
}

func (s *Service) OnRejected(ctx context.Context, ap *approvals.Approval, decidedBy uuid.UUID) error {
	return s.close(ctx, ap, StatusDenied, decidedBy, "action.denied")
}

func (s *Service) OnExpired(ctx context.Context, ap *approvals.Approval) error {
	return s.close(ctx, ap, StatusExpired, uuid.Nil, "action.expired")
}

func (s *Service) close(ctx context.Context, ap *approvals.Approval, status Status, by uuid.UUID, act string) error {
	a, err := s.repo.GetInOrg(ctx, ap.OrgID, ap.SubjectID)
	if err != nil {
		return err
	}
	if !a.RequiresApproval() {
		return nil
	}
	if err := s.repo.UpdateStatus(ctx, a.ID, status, nil); err != nil {
		return err
	}
	a.Status = status
	s.auditWrite(ctx, a.WorkspaceID, by, act, a.ID.String(), "success", s.details(a, nil))
	return nil
}

// --- reads ---

// GetInWorkspace returns an action only within the caller's workspace.
func (s *Service) GetInWorkspace(ctx context.Context, workspaceID, id uuid.UUID) (*Action, error) {
	if id == uuid.Nil || workspaceID == uuid.Nil {
		return nil, fmt.Errorf("action id required")
	}
	return s.repo.GetInOrg(ctx, workspaceID, id)
}

func (s *Service) ListByWorkspace(ctx context.Context, workspaceID uuid.UUID) ([]*Action, error) {
	if workspaceID == uuid.Nil {
		return nil, fmt.Errorf("workspace_id required")
	}
	return s.repo.ListByWorkspace(ctx, workspaceID)
}

// details is what every audit event for an action carries.
func (s *Service) details(a *Action, d *actionpolicy.Decision) map[string]any {
	m := map[string]any{
		"tool":              actionpolicy.ToolKey(a.ConnectorKey, a.ActionName),
		"risk":              a.Risk,
		"requested_by":      a.ActorID,
		"requested_by_kind": a.RequestedByKind,
	}
	if a.AgentDefinitionID != nil {
		m["agent_id"] = *a.AgentDefinitionID
		m["agent_version"] = a.AgentVersion
	}
	if a.ApprovalID != nil {
		m["approval_id"] = *a.ApprovalID
	}
	if d != nil {
		m["policy_decision"] = d
	}
	return m
}

func (s *Service) auditWrite(ctx context.Context, wsID, actorID uuid.UUID, act, resourceID, outcome string, details map[string]any) {
	if s.audit == nil {
		return
	}
	if err := s.audit.WriteAudit(ctx, wsID, actorID, act, resourceID, outcome, details); err != nil {
		s.log.Warn("action audit write failed", "action", act, "error", err)
	}
}

func extractSensitivity(payload json.RawMessage) string {
	if len(payload) == 0 {
		return "internal"
	}
	var m map[string]any
	if err := json.Unmarshal(payload, &m); err != nil {
		return "internal"
	}
	if v, ok := m["sensitivity"].(string); ok && v != "" {
		return v
	}
	return "internal"
}
