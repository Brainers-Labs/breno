package domain

import (
	"context"
	"errors"

	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

// Memory scopes (migration 075). Scope answers "who may see this memory":
//
//	ScopePrivate   — only OwnerID (my commitments, my captures)
//	ScopeWorkspace — every member of the workspace
//
// Workspace boundaries themselves are enforced by org_id; sensitivity labels
// narrow further for confidential/restricted knowledge.
const (
	ScopePrivate   = "private"
	ScopeWorkspace = "workspace"
)

// ErrNotVisible is returned when a write targets a private memory that
// belongs to someone else.
var ErrNotVisible = errors.New("memory not visible to caller")

type ctxKey int

const (
	viewerKey ctxKey = iota
	systemKey
)

// WithViewer sets the user whose private memories a read may include. HTTP
// requests don't need it: the authenticated identity is used by default.
func WithViewer(ctx context.Context, userID uuid.UUID) context.Context {
	return context.WithValue(ctx, viewerKey, userID)
}

// AsSystem marks background maintenance (decay, consolidation, pattern
// discovery) that must operate on every memory regardless of owner. Never use
// it for anything that returns memories to a person or an agent.
func AsSystem(ctx context.Context) context.Context {
	return context.WithValue(ctx, systemKey, true)
}

// IsSystem reports whether ctx was marked by AsSystem.
func IsSystem(ctx context.Context) bool {
	v, _ := ctx.Value(systemKey).(bool)
	return v
}

// ViewerFrom returns the user whose private memories are visible in ctx, or
// uuid.Nil when there is none — in which case only workspace memories are
// visible (fail closed).
func ViewerFrom(ctx context.Context) uuid.UUID {
	if v, ok := ctx.Value(viewerKey).(uuid.UUID); ok {
		return v
	}
	if rc := types.FromContext(ctx); rc != nil && rc.Identity != nil {
		return rc.Identity.UserID
	}
	return uuid.Nil
}

// VisibleTo reports whether rec may be shown to viewer.
func (r *MemoryRecord) VisibleTo(viewer uuid.UUID) bool {
	if r.Scope != ScopePrivate {
		return true
	}
	return r.OwnerID != nil && *r.OwnerID == viewer && viewer != uuid.Nil
}
