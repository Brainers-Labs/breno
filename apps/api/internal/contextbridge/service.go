package contextbridge

import (
	"company-brain/api/internal/infrastructure/database/postgres"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	domain "company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

var (
	ErrNotMember      = errors.New("actor not member of workspace")
	ErrAlreadyDecided = errors.New("bridge already decided")
	ErrNotConsented   = errors.New("bridge not consented")
	ErrNotOwner       = errors.New("only requesting actor may consent")
	ErrExpired        = errors.New("bridge expired")
	ErrSameWorkspace  = errors.New("source and target must differ")
)

// MembershipChecker validates actor membership in both workspaces (arch §5).
type MembershipChecker interface {
	IsMember(ctx context.Context, userID, workspaceID uuid.UUID) (bool, error)
}

// MemoryRecaller is the target-workspace retrieval port (explicit workspace_id).
type MemoryRecaller interface {
	Recall(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, query string) ([]*domain.MemoryRecord, error)
}

// LabelEnforcer filters target workspace records by sensitivity grant.
type LabelEnforcer interface {
	FilterMemoryRecords(ctx context.Context, workspaceID, actorID uuid.UUID, roleIDs []uuid.UUID, records []*domain.MemoryRecord) ([]*domain.MemoryRecord, error)
}

// AuditWriter writes immutable AuditEvents per bridging act (arch §2, §5).
type AuditWriter interface {
	WriteAudit(ctx context.Context, orgID, actorID uuid.UUID, action, resourceType, resourceID, outcome string) error
}

// Service is the Context Bridge domain service — per-request, audited, opt-in.
type Service struct {
	repo       Repository
	membership MembershipChecker
	enforcer   LabelEnforcer
	memory     MemoryRecaller
	audit      AuditWriter
	log        *slog.Logger
}

func NewService(repo Repository, membership MembershipChecker, enforcer LabelEnforcer, memory MemoryRecaller, audit AuditWriter, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{repo: repo, membership: membership, enforcer: enforcer, memory: memory, audit: audit, log: log}
}

// RequestBridge creates a pending bridge after dual membership check.
func (s *Service) RequestBridge(ctx context.Context, sourceWS, targetWS, actorID uuid.UUID, reason string) (*BridgeRequest, error) {
	if sourceWS == uuid.Nil || targetWS == uuid.Nil || actorID == uuid.Nil {
		return nil, fmt.Errorf("source, target, actor required")
	}
	if sourceWS == targetWS {
		return nil, ErrSameWorkspace
	}
	if err := s.checkMembership(ctx, actorID, sourceWS, targetWS); err != nil {
		s.auditWrite(ctx, sourceWS, actorID, "bridge.requested", "", "denied")
		return nil, err
	}
	now := time.Now()
	exp := now.Add(24 * time.Hour)
	b := &BridgeRequest{
		ID:                uuid.New(),
		SourceWorkspaceID: sourceWS,
		TargetWorkspaceID: targetWS,
		ActorID:           actorID,
		Reason:            reason,
		Status:            StatusPending,
		CreatedAt:         now,
		ExpiresAt:         &exp,
		UpdatedAt:         now,
	}
	if err := s.repo.Create(ctx, b); err != nil {
		return nil, err
	}
	s.log.Info("bridge requested", slog.String("bridge_id", b.ID.String()), slog.String("workspace_id", sourceWS.String()), slog.String("actor_id", actorID.String()))
	s.auditWrite(ctx, sourceWS, actorID, "bridge.requested", b.ID.String(), "success")
	return b, nil
}

// ConfirmBridge grants consent — caller must be original actor and still member.
func (s *Service) ConfirmBridge(ctx context.Context, bridgeID, actorID uuid.UUID) (*BridgeRequest, error) {
	if bridgeID == uuid.Nil || actorID == uuid.Nil {
		return nil, fmt.Errorf("bridge_id and actor_id required")
	}
	b, err := s.repo.Get(ctx, bridgeID)
	if err != nil {
		return nil, err
	}
	if b.ActorID != actorID {
		s.auditWrite(ctx, b.SourceWorkspaceID, actorID, "bridge.consented", bridgeID.String(), "denied")
		return nil, ErrNotOwner
	}
	if b.Status != StatusPending {
		return nil, ErrAlreadyDecided
	}
	if b.IsExpired() {
		_ = s.repo.UpdateStatus(ctx, bridgeID, StatusExpired, nil)
		s.auditWrite(ctx, b.SourceWorkspaceID, actorID, "bridge.consented", bridgeID.String(), "denied")
		return nil, ErrExpired
	}
	if err := s.checkMembership(ctx, actorID, b.SourceWorkspaceID, b.TargetWorkspaceID); err != nil {
		s.auditWrite(ctx, b.SourceWorkspaceID, actorID, "bridge.consented", bridgeID.String(), "denied")
		return nil, err
	}
	now := time.Now()
	if err := s.repo.UpdateStatus(ctx, bridgeID, StatusConsented, &now); err != nil {
		return nil, err
	}
	b.Status = StatusConsented
	b.ConsentedAt = &now
	s.log.Info("bridge consented", slog.String("bridge_id", bridgeID.String()), slog.String("workspace_id", b.SourceWorkspaceID.String()), slog.String("actor_id", actorID.String()))
	s.auditWrite(ctx, b.SourceWorkspaceID, actorID, "bridge.consented", bridgeID.String(), "success")
	return b, nil
}

// DenyBridge explicitly denies a pending bridge.
func (s *Service) DenyBridge(ctx context.Context, bridgeID, actorID uuid.UUID) (*BridgeRequest, error) {
	if bridgeID == uuid.Nil || actorID == uuid.Nil {
		return nil, fmt.Errorf("bridge_id and actor_id required")
	}
	b, err := s.repo.Get(ctx, bridgeID)
	if err != nil {
		return nil, err
	}
	if b.ActorID != actorID {
		return nil, ErrNotOwner
	}
	if b.Status != StatusPending {
		return nil, ErrAlreadyDecided
	}
	if err := s.repo.UpdateStatus(ctx, bridgeID, StatusDenied, nil); err != nil {
		return nil, err
	}
	b.Status = StatusDenied
	s.auditWrite(ctx, b.SourceWorkspaceID, actorID, "bridge.denied", bridgeID.String(), "success")
	return b, nil
}

// Get returns a bridge by ID.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*BridgeRequest, error) {
	if id == uuid.Nil {
		return nil, fmt.Errorf("bridge id required")
	}
	return s.repo.Get(ctx, id)
}

// List returns bridges for an actor.
func (s *Service) List(ctx context.Context, actorID uuid.UUID) ([]*BridgeRequest, error) {
	if actorID == uuid.Nil {
		return nil, fmt.Errorf("actor_id required")
	}
	return s.repo.ListByActor(ctx, actorID)
}

// IsConsented reports whether bridgeID is in consented, non-expired state.
func (s *Service) IsConsented(ctx context.Context, bridgeID uuid.UUID) (bool, error) {
	b, err := s.repo.Get(ctx, bridgeID)
	if err != nil {
		return false, err
	}
	if b.IsExpired() && b.Status == StatusPending {
		_ = s.repo.UpdateStatus(ctx, bridgeID, StatusExpired, nil)
		return false, nil
	}
	return b.IsConsented(), nil
}

// RetrieveWithBridge performs the consented retrieval from the target workspace.
// It checks IsConsented, dual membership, then recalls with explicit target
// workspace_id and filters via sensitivity grant (arch §4).
func (s *Service) RetrieveWithBridge(ctx context.Context, bridgeID uuid.UUID, actorID uuid.UUID, roleIDs []uuid.UUID, query string) ([]*domain.MemoryRecord, error) {
	b, err := s.repo.Get(ctx, bridgeID)
	if err != nil {
		return nil, err
	}
	if b.ActorID != actorID {
		s.auditWrite(ctx, b.SourceWorkspaceID, actorID, "bridge.retrieved", bridgeID.String(), "denied")
		return nil, ErrNotOwner
	}
	if !b.IsConsented() {
		if b.IsExpired() {
			_ = s.repo.UpdateStatus(ctx, bridgeID, StatusExpired, nil)
			s.auditWrite(ctx, b.SourceWorkspaceID, actorID, "bridge.retrieved", bridgeID.String(), "denied")
			return nil, ErrExpired
		}
		s.auditWrite(ctx, b.SourceWorkspaceID, actorID, "bridge.retrieved", bridgeID.String(), "denied")
		return nil, ErrNotConsented
	}
	if err := s.checkMembership(ctx, actorID, b.SourceWorkspaceID, b.TargetWorkspaceID); err != nil {
		s.auditWrite(ctx, b.SourceWorkspaceID, actorID, "bridge.retrieved", bridgeID.String(), "denied")
		return nil, err
	}
	if s.memory == nil {
		s.auditWrite(ctx, b.SourceWorkspaceID, actorID, "bridge.retrieved", bridgeID.String(), "success")
		return nil, nil
	}
	// Consent and membership in both workspaces are verified above, so this
	// read deliberately crosses into the target workspace's rows.
	records, err := s.memory.Recall(postgres.WithOrgID(ctx, b.TargetWorkspaceID), b.TargetWorkspaceID, domain.LayerLongTerm, query)
	if err != nil {
		return nil, err
	}
	if s.enforcer != nil {
		filtered, ferr := s.enforcer.FilterMemoryRecords(ctx, b.TargetWorkspaceID, actorID, roleIDs, records)
		if ferr != nil {
			return nil, ferr
		}
		records = filtered
	}
	s.log.Info("bridge retrieved", slog.String("bridge_id", bridgeID.String()), slog.String("workspace_id", b.SourceWorkspaceID.String()), slog.String("actor_id", actorID.String()), slog.Int("count", len(records)))
	s.auditWrite(ctx, b.SourceWorkspaceID, actorID, "bridge.retrieved", bridgeID.String(), "success")
	return records, nil
}

func (s *Service) checkMembership(ctx context.Context, actorID, sourceWS, targetWS uuid.UUID) error {
	if s.membership == nil {
		return nil
	}
	ok, err := s.membership.IsMember(ctx, actorID, sourceWS)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: source", ErrNotMember)
	}
	ok, err = s.membership.IsMember(ctx, actorID, targetWS)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: target", ErrNotMember)
	}
	return nil
}

func (s *Service) auditWrite(ctx context.Context, orgID, actorID uuid.UUID, action, resourceID, outcome string) {
	if s.audit == nil {
		return
	}
	_ = s.audit.WriteAudit(ctx, orgID, actorID, action, "context_bridge", resourceID, outcome)
}
