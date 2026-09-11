package labels

import (
	"context"
	"fmt"
	"log/slog"

	"company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

// Enforcer checks workspace + sensitivity grants on every retrieval path (arch §4).
// It extends the RBAC path (RequirePermission) — does not fork it.
type Enforcer struct {
	svc *Service
	log *slog.Logger
}

func NewEnforcer(svc *Service, log *slog.Logger) *Enforcer {
	if log == nil {
		log = slog.Default()
	}
	return &Enforcer{svc: svc, log: log}
}

// EnforceRead returns nil when actor may read a resource with resourceSensitivity
// in workspace. Call from every retrieval handler: GetDocument, Recall, search pipeline.
func (e *Enforcer) EnforceRead(ctx context.Context, workspaceID, actorID uuid.UUID, roleIDs []uuid.UUID, resourceSensitivity string) error {
	if workspaceID == uuid.Nil || actorID == uuid.Nil {
		return fmt.Errorf("workspace_id and actor_id required")
	}
	allowed, err := e.svc.Allowed(ctx, workspaceID, actorID, roleIDs)
	if err != nil {
		return fmt.Errorf("enforce read: %w", err)
	}
	if !CanRead(allowed, resourceSensitivity) {
		e.log.Warn("sensitivity denied",
			slog.String("workspace_id", workspaceID.String()),
			slog.String("actor_id", actorID.String()),
			slog.String("sensitivity", resourceSensitivity),
		)
		return fmt.Errorf("forbidden: sensitivity %q not granted", resourceSensitivity)
	}
	return nil
}

// FilterAllowed returns the subset of labels whose records pass CanRead.
// Handy for list endpoints that must not leak existence of denied items.
func (e *Enforcer) FilterAllowed(ctx context.Context, workspaceID, actorID uuid.UUID, roleIDs []uuid.UUID, sensitivities []string) ([]string, error) {
	allowed, err := e.svc.Allowed(ctx, workspaceID, actorID, roleIDs)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(sensitivities))
	for _, s := range sensitivities {
		if CanRead(allowed, s) {
			out = append(out, s)
		}
	}
	return out, nil
}

// FilterMemoryRecords returns only records whose sensitivity is allowed.
// Every retrieval call that touches memory should thread workspace_id, actor,
// permissions, scope + now sensitivity grant (arch §4) — use this after Recall.
func (e *Enforcer) FilterMemoryRecords(ctx context.Context, workspaceID, actorID uuid.UUID, roleIDs []uuid.UUID, records []*domain.MemoryRecord) ([]*domain.MemoryRecord, error) {
	allowed, err := e.svc.Allowed(ctx, workspaceID, actorID, roleIDs)
	if err != nil {
		return nil, err
	}
	out := make([]*domain.MemoryRecord, 0, len(records))
	for _, r := range records {
		if CanRead(allowed, r.Sensitivity) {
			out = append(out, r)
		}
	}
	return out, nil
}
