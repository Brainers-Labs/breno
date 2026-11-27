package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"company-brain/api/internal/approvals"
	"company-brain/api/internal/governance/actionpolicy"

	"github.com/google/uuid"
)

// ErrNotSessionOwner means the caller did not create the session and may not
// ask for an approval on its behalf.
var ErrNotSessionOwner = errors.New("harness: caller does not own this session")

// ErrNotRunning means the session is not in a state that can request approval.
var ErrNotRunning = errors.New("harness: session is not running")

// ApprovalService is the subset of approvals.Service the harness needs.
type ApprovalService interface {
	Request(ctx context.Context, req approvals.Request) (*approvals.Approval, error)
	Get(ctx context.Context, orgID, id uuid.UUID) (*approvals.Approval, error)
}

// JobQueue enqueues a resume after an approval. The runtime worker consumes
// it; a nil queue means the control plane only records the decision.
type JobQueue interface {
	EnqueueResume(ctx context.Context, orgID, sessionID uuid.UUID) error
}

// ApprovalRequest is a session asking a human to approve a consequential step.
type ApprovalRequest struct {
	SessionID     uuid.UUID
	UserID        uuid.UUID
	Title         string
	Reason        string
	Risk          actionpolicy.Risk
	Payload       json.RawMessage
	Evidence      json.RawMessage
	ApproverRoles []string
	TTL           time.Duration
}

// ApprovalView is the safe status projection for the model/user.
type ApprovalView struct {
	ID           uuid.UUID  `json:"id"`
	SessionID    uuid.UUID  `json:"session_id"`
	Title        string     `json:"title"`
	Risk         string     `json:"risk"`
	Status       string     `json:"status"`
	Reason       string     `json:"reason"`
	DecisionNote string     `json:"decision_note,omitempty"`
	ExpiresAt    time.Time  `json:"expires_at"`
	DecidedAt    *time.Time `json:"decided_at,omitempty"`
	SessionState string     `json:"session_status"`
}

// Service is the control-plane bridge between a harness session and the
// approval system.
type Service struct {
	Store     Store
	Approvals ApprovalService
	Jobs      JobQueue
	Log       *slog.Logger
}

// NewService wires the bridge.
func NewService(store Store, approvalsSvc ApprovalService, jobs JobQueue, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{Store: store, Approvals: approvalsSvc, Jobs: jobs, Log: log}
}

// RequestApproval pauses a running session and files a real approval.
func (s *Service) RequestApproval(ctx context.Context, orgID uuid.UUID, req ApprovalRequest) (*approvals.Approval, error) {
	if s == nil || s.Store == nil || s.Approvals == nil {
		return nil, errors.New("harness: approval bridge is not configured")
	}
	session, err := s.Store.GetSession(ctx, orgID, req.SessionID)
	if err != nil {
		return nil, err
	}
	if session.CreatedBy == nil || *session.CreatedBy != req.UserID {
		return nil, ErrNotSessionOwner
	}
	if session.Status != StatusRunning {
		return nil, ErrNotRunning
	}
	risk := req.Risk
	if !risk.Valid() {
		risk = actionpolicy.RiskMedium
	}
	roles := req.ApproverRoles
	if len(roles) == 0 {
		roles = []string{actionpolicy.RoleOwner, actionpolicy.RoleAdmin}
	}
	ttl := req.TTL
	if ttl <= 0 {
		ttl = actionpolicy.DefaultTTL
	}
	payload := req.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	evidence := req.Evidence
	if len(evidence) == 0 {
		evidence = json.RawMessage(`[]`)
	}
	title := req.Title
	if title == "" {
		title = "Employee approval: " + session.Task
	}
	approval, err := s.Approvals.Request(ctx, approvals.Request{
		OrgID:             orgID,
		SubjectType:       approvals.SubjectHarnessSession,
		SubjectID:         session.ID,
		Title:             title,
		RequestedBy:       &req.UserID,
		RequestedByKind:   actionpolicy.KindAgent,
		AgentDefinitionID: session.EmployeeID,
		AgentVersion:      session.EmployeeVersion,
		Reason:            req.Reason,
		Payload:           payload,
		Evidence:          evidence,
		Decision: actionpolicy.Decision{
			Outcome:             actionpolicy.Approve,
			Risk:                risk,
			TTL:                 ttl,
			ApproverRoles:       roles,
			RequesterMayApprove: risk == actionpolicy.RiskLow || risk == actionpolicy.RiskMedium,
			Reason:              "employee requested a consequential step",
		},
	})
	if err != nil {
		return nil, fmt.Errorf("harness: request approval: %w", err)
	}
	if _, err := s.Store.AppendEvent(ctx, orgID, session.ID, EventApprovalRequested, mustJSON(map[string]any{
		"approval_id": approval.ID, "title": approval.Title, "risk": approval.Risk,
	})); err != nil {
		return nil, err
	}
	if err := session.Transition(StatusWaitingApproval); err != nil {
		return nil, err
	}
	if err := s.Store.UpdateSession(ctx, session); err != nil {
		return nil, err
	}
	return approval, nil
}

// ApprovalStatus returns the approval and the session state it belongs to.
func (s *Service) ApprovalStatus(ctx context.Context, orgID, userID, approvalID uuid.UUID) (*ApprovalView, error) {
	if s == nil || s.Store == nil || s.Approvals == nil {
		return nil, errors.New("harness: approval bridge is not configured")
	}
	a, err := s.Approvals.Get(ctx, orgID, approvalID)
	if err != nil {
		return nil, err
	}
	if a.SubjectType != approvals.SubjectHarnessSession {
		return nil, errors.New("harness: approval is not for an employee session")
	}
	session, err := s.Store.GetSession(ctx, orgID, a.SubjectID)
	if err != nil {
		return nil, err
	}
	if session.CreatedBy == nil || *session.CreatedBy != userID {
		return nil, ErrNotSessionOwner
	}
	return &ApprovalView{
		ID: a.ID, SessionID: a.SubjectID, Title: a.Title, Risk: string(a.Risk),
		Status: string(a.Status), Reason: a.Reason, DecisionNote: a.DecisionNote,
		ExpiresAt: a.ExpiresAt, DecidedAt: a.DecidedAt, SessionState: string(session.Status),
	}, nil
}

// OnApproved records the decision, moves the session back to running and
// queues a resume for the runtime worker.
func (s *Service) OnApproved(ctx context.Context, a *approvals.Approval, decidedBy uuid.UUID) error {
	session, err := s.Store.GetSession(ctx, a.OrgID, a.SubjectID)
	if err != nil {
		return err
	}
	if session.Status != StatusWaitingApproval {
		return nil
	}
	if _, err := s.Store.AppendEvent(ctx, a.OrgID, session.ID, EventApprovalDecided, mustJSON(map[string]any{
		"approval_id": a.ID, "approved": true, "decided_by": decidedBy,
	})); err != nil {
		return err
	}
	if err := session.Transition(StatusRunning); err != nil {
		return err
	}
	if err := s.Store.UpdateSession(ctx, session); err != nil {
		return err
	}
	if s.Jobs != nil {
		return s.Jobs.EnqueueResume(ctx, a.OrgID, session.ID)
	}
	return nil
}

// OnRejected records the denial and cancels the session.
func (s *Service) OnRejected(ctx context.Context, a *approvals.Approval, decidedBy uuid.UUID) error {
	return s.finish(ctx, a, decidedBy, false)
}

// OnExpired records expiry and cancels the session.
func (s *Service) OnExpired(ctx context.Context, a *approvals.Approval) error {
	return s.finish(ctx, a, uuid.Nil, false)
}

func (s *Service) finish(ctx context.Context, a *approvals.Approval, decidedBy uuid.UUID, approved bool) error {
	session, err := s.Store.GetSession(ctx, a.OrgID, a.SubjectID)
	if err != nil {
		return err
	}
	if session.Status != StatusWaitingApproval {
		return nil
	}
	if _, err := s.Store.AppendEvent(ctx, a.OrgID, session.ID, EventApprovalDecided, mustJSON(map[string]any{
		"approval_id": a.ID, "approved": approved, "decided_by": decidedBy,
	})); err != nil {
		return err
	}
	if err := session.Transition(StatusCancelled); err != nil {
		return err
	}
	return s.Store.UpdateSession(ctx, session)
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
