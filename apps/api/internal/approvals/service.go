package approvals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"company-brain/api/internal/governance/actionpolicy"

	"github.com/google/uuid"
)

// SubjectHandler applies a decision to the thing that was waiting on it.
type SubjectHandler interface {
	OnApproved(ctx context.Context, a *Approval, decidedBy uuid.UUID) error
	OnRejected(ctx context.Context, a *Approval, decidedBy uuid.UUID) error
	OnExpired(ctx context.Context, a *Approval) error
}

// AuditWriter records approval events in audit_logs.
type AuditWriter interface {
	Write(ctx context.Context, orgID uuid.UUID, userID *uuid.UUID, act string, a *Approval, outcome string, details map[string]any) error
}

// Notifier best-effort tells whoever can currently decide about a
// newly-requested approval — never the source of truth (the approval row
// is), so Request never fails because of it.
type Notifier interface {
	NotifyRequested(ctx context.Context, orgID uuid.UUID, roles []string, requestedBy *uuid.UUID, requesterMayApprove bool, title string) error
}

// Service is the approval system.
type Service struct {
	repo     Repository
	audit    AuditWriter
	notify   Notifier
	subjects map[string]SubjectHandler
	now      func() time.Time
	log      *slog.Logger
}

func NewService(repo Repository, audit AuditWriter, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{repo: repo, audit: audit, subjects: map[string]SubjectHandler{}, now: time.Now, log: log}
}

// Handle registers the handler for a subject type.
func (s *Service) Handle(subjectType string, h SubjectHandler) { s.subjects[subjectType] = h }

// SetNotifier wires the optional push-notification channel — mirrors every
// other optional-integration setter in this codebase (SetWhatsAppSender,
// SetTranscriber, …): safe to never call, Request just skips notifying.
func (s *Service) SetNotifier(n Notifier) { s.notify = n }

// SetClock replaces time.Now (tests).
func (s *Service) SetClock(now func() time.Time) { s.now = now }

// Request opens an approval for a subject the policy said must wait.
func (s *Service) Request(ctx context.Context, req Request) (*Approval, error) {
	if req.OrgID == uuid.Nil || req.SubjectID == uuid.Nil || req.Title == "" {
		return nil, ErrInvalidInput
	}
	if req.SubjectType != SubjectAction && req.SubjectType != SubjectWorkflowStep &&
		req.SubjectType != SubjectMcpCapture && req.SubjectType != SubjectHarnessSession {
		return nil, ErrInvalidInput
	}
	d := req.Decision
	if d.Outcome != actionpolicy.Approve || !d.Risk.Valid() {
		return nil, fmt.Errorf("%w: policy outcome %q", ErrInvalidInput, d.Outcome)
	}
	if len(d.ApproverRoles) == 0 && !(d.RequesterMayApprove && req.RequestedBy != nil) {
		return nil, fmt.Errorf("%w: nobody could decide it", ErrInvalidInput)
	}
	ttl := d.TTL
	if ttl <= 0 {
		ttl = actionpolicy.DefaultTTL
	}
	kind := req.RequestedByKind
	if kind == "" {
		kind = actionpolicy.KindUser
	}
	decision, _ := json.Marshal(d)
	roles := d.ApproverRoles
	if roles == nil {
		roles = []string{}
	}
	now := s.now()
	a := &Approval{
		ID: uuid.New(), OrgID: req.OrgID, SubjectType: req.SubjectType, SubjectID: req.SubjectID,
		Title: req.Title, Risk: d.Risk, RequestedBy: req.RequestedBy, RequestedByKind: kind,
		AgentDefinitionID: req.AgentDefinitionID, AgentVersion: req.AgentVersion, Reason: req.Reason,
		Payload: req.Payload, Evidence: req.Evidence, ApproverRoles: roles,
		RequesterMayApprove: d.RequesterMayApprove, PolicyDecision: decision, Status: StatusPending,
		ExpiresAt: now.Add(ttl), CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.Create(ctx, a); err != nil {
		return nil, err
	}
	s.write(ctx, a.OrgID, a.RequestedBy, "approval.requested", a, "success", nil)
	if s.notify != nil {
		// Resolving approvers and reaching Apple/Google is real network
		// latency that has no place on the path that opens an approval — a
		// detached context so it isn't cut short the instant this request's
		// response is written.
		go func() { // #nosec G118 -- detached background work intentionally outlives the request
			if err := s.notify.NotifyRequested(context.Background(), a.OrgID, a.ApproverRoles, a.RequestedBy, a.RequesterMayApprove, "Needs your approval: "+a.Title); err != nil {
				s.log.Warn("approvals: notify failed", "approval_id", a.ID, "error", err)
			}
		}()
	}
	return a, nil
}

// Result of a decision.
type Result struct {
	Approval *Approval `json:"approval"`
	// SubjectError is set when the decision was recorded but applying it
	// failed (e.g. the connector rejected the approved message).
	SubjectError string `json:"subject_error,omitempty"`
}

// Decide approves or rejects on behalf of a member with role.
func (s *Service) Decide(ctx context.Context, orgID, id, userID uuid.UUID, role string, approve bool, note string) (*Result, error) {
	a, err := s.repo.Get(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	act := "approval.rejected"
	status := StatusRejected
	if approve {
		act, status = "approval.approved", StatusApproved
	}
	if a.Status != StatusPending {
		return nil, ErrNotPending
	}
	now := s.now()
	if !a.IsOpen(now) {
		s.expire(ctx, a)
		s.write(ctx, orgID, &userID, act, a, "denied", map[string]any{"reason": "expired"})
		return nil, ErrExpired
	}
	if !a.MayBeDecidedBy(userID, role) {
		s.write(ctx, orgID, &userID, act, a, "denied", map[string]any{"reason": "not eligible", "role": role})
		return nil, ErrNotEligible
	}
	decided, err := s.repo.Decide(ctx, orgID, id, status, userID, note, now)
	if err != nil {
		return nil, err
	}
	s.write(ctx, orgID, &userID, act, decided, "success", map[string]any{"role": role})

	res := &Result{Approval: decided}
	h := s.subjects[decided.SubjectType]
	if h == nil {
		res.SubjectError = ErrUnknownSubject.Error()
		return res, nil
	}
	if approve {
		err = h.OnApproved(ctx, decided, userID)
	} else {
		err = h.OnRejected(ctx, decided, userID)
	}
	if err != nil {
		s.log.Warn("approval decided but subject update failed", "approval_id", id, "error", err)
		res.SubjectError = err.Error()
	}
	return res, nil
}

// Cancel withdraws a pending approval (its subject went away).
func (s *Service) Cancel(ctx context.Context, orgID, id uuid.UUID) error {
	a, err := s.repo.Close(ctx, orgID, id, StatusCancelled)
	if err != nil {
		return err
	}
	s.write(ctx, orgID, nil, "approval.cancelled", a, "success", nil)
	return nil
}

// ExpireDue closes every lapsed approval in a workspace and tells its subject.
func (s *Service) ExpireDue(ctx context.Context, orgID uuid.UUID) (int, error) {
	due, err := s.repo.DuePending(ctx, orgID, s.now())
	if err != nil {
		return 0, err
	}
	n := 0
	for _, a := range due {
		if s.expire(ctx, a) {
			n++
		}
	}
	return n, nil
}

func (s *Service) expire(ctx context.Context, a *Approval) bool {
	closed, err := s.repo.Close(ctx, a.OrgID, a.ID, StatusExpired)
	if err != nil {
		return false // someone decided it first
	}
	s.write(ctx, a.OrgID, nil, "approval.expired", closed, "success", nil)
	if h := s.subjects[closed.SubjectType]; h != nil {
		if err := h.OnExpired(ctx, closed); err != nil {
			s.log.Warn("approval expired but subject update failed", "approval_id", a.ID, "error", err)
		}
	}
	return true
}

// Get returns one approval in the workspace.
func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (*Approval, error) {
	return s.repo.Get(ctx, orgID, id)
}

// View is an approval as one member sees it.
type View struct {
	*Approval
	// Expired is true for a pending approval whose time ran out but that the
	// sweeper hasn't closed yet.
	Expired   bool `json:"expired"`
	CanDecide bool `json:"can_decide"`
}

// Filters for List.
const (
	FilterPending = "pending"
	FilterDecided = "decided"
	FilterAll     = "all"
)

// List returns the workspace's approvals for a member, marking which ones they
// can decide. "pending" lists only open, unexpired approvals.
func (s *Service) List(ctx context.Context, orgID, userID uuid.UUID, role, filter string) ([]View, error) {
	var statuses []Status
	switch filter {
	case "", FilterPending:
		statuses = []Status{StatusPending}
	case FilterDecided:
		statuses = []Status{StatusApproved, StatusRejected, StatusExpired, StatusCancelled}
	case FilterAll:
	default:
		return nil, fmt.Errorf("%w: unknown filter %q", ErrInvalidInput, filter)
	}
	items, err := s.repo.List(ctx, orgID, statuses, 100)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := make([]View, 0, len(items))
	for _, a := range items {
		expired := a.Status == StatusPending && !a.IsOpen(now)
		if expired && filter != FilterAll && filter != FilterDecided {
			continue
		}
		out = append(out, View{Approval: a, Expired: expired, CanDecide: !expired && a.Status == StatusPending && a.MayBeDecidedBy(userID, role)})
	}
	return out, nil
}

func (s *Service) write(ctx context.Context, orgID uuid.UUID, userID *uuid.UUID, act string, a *Approval, outcome string, details map[string]any) {
	if s.audit == nil {
		return
	}
	if err := s.audit.Write(ctx, orgID, userID, act, a, outcome, details); err != nil {
		s.log.Warn("approval audit write failed", "action", act, "error", err)
	}
}

// IsClientError reports errors that are the caller's fault (4xx).
func IsClientError(err error) bool {
	return errors.Is(err, ErrNotFound) || errors.Is(err, ErrNotPending) || errors.Is(err, ErrExpired) ||
		errors.Is(err, ErrNotEligible) || errors.Is(err, ErrInvalidInput)
}
