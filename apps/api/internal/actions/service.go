package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"company-brain/api/internal/attention"
	"company-brain/api/internal/workspace"

	"github.com/google/uuid"
)

// MembershipChecker validates actor membership in a workspace.
type MembershipChecker interface {
	IsMember(ctx context.Context, userID, workspaceID uuid.UUID) (bool, error)
}

// WorkspaceReader resolves workspace type for allow-list check.
type WorkspaceReader interface {
	Get(ctx context.Context, workspaceID uuid.UUID) (*workspace.Workspace, error)
}

// LabelEnforcer checks sensitivity grants before execution.
type LabelEnforcer interface {
	EnforceRead(ctx context.Context, workspaceID, actorID uuid.UUID, roleIDs []uuid.UUID, resourceSensitivity string) error
}

// AuditWriter writes action audit_logs entries.
type AuditWriter interface {
	WriteAudit(ctx context.Context, workspaceID, actorID uuid.UUID, action, resourceID, outcome string) error
}

// WorkflowGate suspends for ladder 2-3 via existing workflow engine (reuse).
type WorkflowGate interface {
	RequestApproval(ctx context.Context, workspaceID, actorID uuid.UUID, event attention.CapturedEvent, decision attention.AutonomyDecision) error
}

// Service is the Actions domain service — thin capability over connector domain.
type Service struct {
	repo          Repository
	membership    MembershipChecker
	workspaceRead WorkspaceReader
	labelEnforcer LabelEnforcer
	audit         AuditWriter
	workflowGate  WorkflowGate
	scorer        attention.Scorer
	draftSvc      *DraftService
	executors     map[string]ActionExecutor
	log           *slog.Logger
}

func NewService(repo Repository, membership MembershipChecker, wsReader WorkspaceReader, labelEnf LabelEnforcer, audit AuditWriter, gate WorkflowGate, scorer attention.Scorer, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	if scorer == nil {
		scorer = attention.NewRuleScorer()
	}
	return &Service{
		repo:          repo,
		membership:    membership,
		workspaceRead: wsReader,
		labelEnforcer: labelEnf,
		audit:         audit,
		workflowGate:  gate,
		scorer:        scorer,
		draftSvc:      NewDraftService(nil),
		executors:     make(map[string]ActionExecutor),
		log:           log,
	}
}

func (s *Service) SetWorkflowGate(g WorkflowGate) { s.workflowGate = g }
func (s *Service) SetDraftService(d *DraftService) { s.draftSvc = d }

func (s *Service) RegisterExecutor(connectorKey string, ex ActionExecutor) {
	s.executors[connectorKey] = ex
}

func (s *Service) executorFor(key string) (ActionExecutor, bool) {
	ex, ok := s.executors[key]
	return ex, ok
}

// PrepareAction generates a Level 2 drafted action via LLM synthesis, storing it as requires_approval.
func (s *Service) PrepareAction(ctx context.Context, ws workspace.Workspace, actorID uuid.UUID, roleIDs []uuid.UUID, connectorKey, actionName, prompt, contextContent string) (*Action, error) {
	if err := s.validateRequest(ws, actorID, connectorKey, actionName); err != nil {
		return nil, err
	}
	if err := s.enforceRequestBoundary(ctx, ws, actorID, connectorKey, actionName); err != nil {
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

	a := s.buildAction(ws, actorID, connectorKey, actionName, payload, 2)
	if err := s.repo.Create(ctx, a); err != nil {
		return nil, err
	}
	s.log.Info("action prepared (level 2 draft)", slog.String("action_id", a.ID.String()), slog.String("workspace_id", ws.ID.String()), slog.String("actor_id", actorID.String()))
	s.auditWrite(ctx, ws.ID, actorID, "action.prepared", a.ID.String(), "success")
	s.maybeSuspend(ctx, ws, actorID, a, 2, payload)
	return a, nil
}

// RequestAction creates a pending action gated by tool boundary + ladder 0-3.
func (s *Service) RequestAction(ctx context.Context, ws workspace.Workspace, actorID uuid.UUID, roleIDs []uuid.UUID, connectorKey, actionName string, payload json.RawMessage) (*Action, error) {
	return s.RequestActionWithPrefs(ctx, ws, actorID, roleIDs, connectorKey, actionName, payload, nil)
}

// RequestActionWithPrefs creates an action applying user preference ladder overrides (e.g. max_level).
func (s *Service) RequestActionWithPrefs(ctx context.Context, ws workspace.Workspace, actorID uuid.UUID, roleIDs []uuid.UUID, connectorKey, actionName string, payload json.RawMessage, prefs map[string]int) (*Action, error) {
	if err := s.validateRequest(ws, actorID, connectorKey, actionName); err != nil {
		return nil, err
	}
	if err := s.enforceRequestBoundary(ctx, ws, actorID, connectorKey, actionName); err != nil {
		return nil, err
	}
	level, err := s.decideLevelWithPrefs(ctx, ws, actorID, payload, prefs)
	if err != nil {
		return nil, err
	}
	if level > 3 {
		return nil, ErrUnsupportedLevel
	}
	a := s.buildAction(ws, actorID, connectorKey, actionName, payload, level)
	if err := s.repo.Create(ctx, a); err != nil {
		return nil, err
	}
	s.log.Info("action requested", slog.String("action_id", a.ID.String()), slog.String("workspace_id", ws.ID.String()), slog.String("actor_id", actorID.String()), slog.Int("ladder_level", level))
	s.auditWrite(ctx, ws.ID, actorID, "action.requested", a.ID.String(), "success")
	s.maybeSuspend(ctx, ws, actorID, a, level, payload)
	return a, nil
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

func (s *Service) enforceRequestBoundary(ctx context.Context, ws workspace.Workspace, actorID uuid.UUID, connectorKey, actionName string) error {
	if err := AllowedToAct(ws.Type, connectorKey, actionName); err != nil {
		s.auditWrite(ctx, ws.ID, actorID, "action.requested", "", "denied")
		return err
	}
	if err := s.checkMembership(ctx, actorID, ws.ID); err != nil {
		s.auditWrite(ctx, ws.ID, actorID, "action.requested", "", "denied")
		return err
	}
	return nil
}

func (s *Service) buildAction(ws workspace.Workspace, actorID uuid.UUID, connectorKey, actionName string, payload json.RawMessage, level int) *Action {
	now := time.Now()
	status := StatusPending
	if level >= 2 {
		status = StatusRequiresApproval
	}
	return &Action{
		ID:           uuid.New(),
		WorkspaceID:  ws.ID,
		ActorID:      actorID,
		ConnectorKey: connectorKey,
		ActionName:   actionName,
		Payload:      payload,
		Status:       status,
		LadderLevel:  level,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}

func (s *Service) maybeSuspend(ctx context.Context, ws workspace.Workspace, actorID uuid.UUID, a *Action, level int, payload json.RawMessage) {
	if level < 2 || s.workflowGate == nil {
		return
	}
	ev := attention.CapturedEvent{ID: a.ID, WorkspaceID: ws.ID, ActorID: actorID, Content: string(payload), Title: a.ActionName}
	decision := attention.AutonomyDecision{Level: attention.LadderLevel(level), RequiresApproval: true, Reason: "action requires approval"}
	_ = s.workflowGate.RequestApproval(ctx, ws.ID, actorID, ev, decision)
}

// ConfirmAction transitions pending → approved, checks same actor + still member.
func (s *Service) ConfirmAction(ctx context.Context, actionID, actorID uuid.UUID) (*Action, error) {
	if actionID == uuid.Nil || actorID == uuid.Nil {
		return nil, fmt.Errorf("action_id and actor_id required")
	}
	a, err := s.repo.Get(ctx, actionID)
	if err != nil {
		return nil, err
	}
	if a.ActorID != actorID {
		s.auditWrite(ctx, a.WorkspaceID, actorID, "action.approved", actionID.String(), "denied")
		return nil, ErrNotOwner
	}
	if a.Status != StatusPending && a.Status != StatusRequiresApproval {
		return nil, ErrAlreadyDecided
	}
	if err := s.checkMembership(ctx, actorID, a.WorkspaceID); err != nil {
		s.auditWrite(ctx, a.WorkspaceID, actorID, "action.approved", actionID.String(), "denied")
		return nil, err
	}
	if err := s.repo.UpdateStatus(ctx, actionID, StatusApproved, nil); err != nil {
		return nil, err
	}
	a.Status = StatusApproved
	now := time.Now()
	a.ApprovedAt = &now
	s.log.Info("action approved", slog.String("action_id", actionID.String()), slog.String("workspace_id", a.WorkspaceID.String()), slog.String("actor_id", actorID.String()))
	s.auditWrite(ctx, a.WorkspaceID, actorID, "action.approved", actionID.String(), "success")
	return a, nil
}

// DenyAction transitions pending/requires_approval → denied, checks same actor + still member.
func (s *Service) DenyAction(ctx context.Context, actionID, actorID uuid.UUID) (*Action, error) {
	if actionID == uuid.Nil || actorID == uuid.Nil {
		return nil, fmt.Errorf("action_id and actor_id required")
	}
	a, err := s.repo.Get(ctx, actionID)
	if err != nil {
		return nil, err
	}
	if a.ActorID != actorID {
		s.auditWrite(ctx, a.WorkspaceID, actorID, "action.denied", actionID.String(), "denied")
		return nil, ErrNotOwner
	}
	if a.Status != StatusPending && a.Status != StatusRequiresApproval {
		return nil, ErrAlreadyDecided
	}
	if err := s.checkMembership(ctx, actorID, a.WorkspaceID); err != nil {
		s.auditWrite(ctx, a.WorkspaceID, actorID, "action.denied", actionID.String(), "denied")
		return nil, err
	}
	if err := s.repo.UpdateStatus(ctx, actionID, StatusDenied, nil); err != nil {
		return nil, err
	}
	a.Status = StatusDenied
	s.log.Info("action denied", slog.String("action_id", actionID.String()), slog.String("workspace_id", a.WorkspaceID.String()), slog.String("actor_id", actorID.String()))
	s.auditWrite(ctx, a.WorkspaceID, actorID, "action.denied", actionID.String(), "success")
	return a, nil
}

// ExecuteAction runs the provider's ExecuteAction after approved + boundary + sensitivity checks.
func (s *Service) ExecuteAction(ctx context.Context, actionID, actorID uuid.UUID, roleIDs []uuid.UUID) (*Action, json.RawMessage, error) {
	if actionID == uuid.Nil || actorID == uuid.Nil {
		return nil, nil, fmt.Errorf("action_id and actor_id required")
	}
	a, err := s.repo.Get(ctx, actionID)
	if err != nil {
		return nil, nil, err
	}
	if err := s.checkExecutePrereqs(ctx, a, actorID, roleIDs); err != nil {
		return nil, nil, err
	}
	ex, ok := s.executorFor(a.ConnectorKey)
	if !ok {
		return nil, nil, fmt.Errorf("no executor for connector %q", a.ConnectorKey)
	}
	if !ex.SupportsAction(a.ActionName) {
		return nil, nil, fmt.Errorf("action %q not supported by %q", a.ActionName, a.ConnectorKey)
	}
	return s.runExecutor(ctx, a, actorID, ex)
}

func (s *Service) checkExecutePrereqs(ctx context.Context, a *Action, actorID uuid.UUID, roleIDs []uuid.UUID) error {
	if a.ActorID != actorID {
		s.auditWrite(ctx, a.WorkspaceID, actorID, "action.executed", a.ID.String(), "denied")
		return ErrNotOwner
	}
	if a.Status != StatusApproved {
		return ErrNotApproved
	}
	if err := s.checkMembership(ctx, actorID, a.WorkspaceID); err != nil {
		s.auditWrite(ctx, a.WorkspaceID, actorID, "action.executed", a.ID.String(), "denied")
		return err
	}
	ws, err := s.resolveWorkspace(ctx, a.WorkspaceID)
	if err != nil {
		return err
	}
	if err := AllowedToAct(ws.Type, a.ConnectorKey, a.ActionName); err != nil {
		s.auditWrite(ctx, a.WorkspaceID, actorID, "action.executed", a.ID.String(), "denied")
		return err
	}
	if s.labelEnforcer != nil {
		sens := extractSensitivity(a.Payload)
		if err := s.labelEnforcer.EnforceRead(ctx, a.WorkspaceID, actorID, roleIDs, sens); err != nil {
			s.auditWrite(ctx, a.WorkspaceID, actorID, "action.executed", a.ID.String(), "denied")
			return fmt.Errorf("sensitivity denied: %w", err)
		}
	}
	return nil
}

func (s *Service) runExecutor(ctx context.Context, a *Action, actorID uuid.UUID, ex ActionExecutor) (*Action, json.RawMessage, error) {
	result, err := ex.ExecuteAction(ctx, a.WorkspaceID, actorID, a.ActionName, a.Payload)
	if err != nil {
		s.auditWrite(ctx, a.WorkspaceID, actorID, "action.executed", a.ID.String(), "failure")
		return nil, nil, err
	}
	if err := s.repo.UpdateStatus(ctx, a.ID, StatusExecuted, result); err != nil {
		return nil, nil, err
	}
	a.Status = StatusExecuted
	a.Result = result
	now := time.Now()
	a.ExecutedAt = &now
	s.log.Info("action executed", slog.String("action_id", a.ID.String()), slog.String("workspace_id", a.WorkspaceID.String()), slog.String("actor_id", actorID.String()))
	s.auditWrite(ctx, a.WorkspaceID, actorID, "action.executed", a.ID.String(), "success")
	return a, result, nil
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (*Action, error) {
	if id == uuid.Nil {
		return nil, fmt.Errorf("action id required")
	}
	return s.repo.Get(ctx, id)
}

func (s *Service) ListByWorkspace(ctx context.Context, workspaceID uuid.UUID) ([]*Action, error) {
	if workspaceID == uuid.Nil {
		return nil, fmt.Errorf("workspace_id required")
	}
	return s.repo.ListByWorkspace(ctx, workspaceID)
}

func (s *Service) decideLevel(ctx context.Context, ws workspace.Workspace, actorID uuid.UUID, payload json.RawMessage) (int, error) {
	return s.decideLevelWithPrefs(ctx, ws, actorID, payload, nil)
}

func (s *Service) decideLevelWithPrefs(ctx context.Context, ws workspace.Workspace, actorID uuid.UUID, payload json.RawMessage, prefs map[string]int) (int, error) {
	if len(payload) == 0 {
		return 1, nil
	}
	ev := attention.CapturedEvent{ID: uuid.New(), WorkspaceID: ws.ID, ActorID: actorID, Content: string(payload), Title: string(payload)}
	score, err := s.scorer.Score(ctx, ws, actorID, ev)
	if err != nil {
		return 1, nil
	}
	decision := attention.Decide(score, ws.Type, prefs)
	if decision.Level > attention.LevelAskApproval {
		return 0, ErrUnsupportedLevel
	}
	return int(decision.Level), nil
}

func (s *Service) checkMembership(ctx context.Context, actorID, workspaceID uuid.UUID) error {
	if s.membership == nil {
		return nil
	}
	ok, err := s.membership.IsMember(ctx, actorID, workspaceID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotMember
	}
	return nil
}

func (s *Service) resolveWorkspace(ctx context.Context, workspaceID uuid.UUID) (workspace.Workspace, error) {
	if s.workspaceRead != nil {
		ws, err := s.workspaceRead.Get(ctx, workspaceID)
		if err == nil && ws != nil {
			return *ws, nil
		}
	}
	return workspace.Workspace{ID: workspaceID, Type: workspace.TypeOrganization}, nil
}

func (s *Service) auditWrite(ctx context.Context, wsID, actorID uuid.UUID, act, resourceID, outcome string) {
	if s.audit == nil {
		return
	}
	_ = s.audit.WriteAudit(ctx, wsID, actorID, act, resourceID, outcome)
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
