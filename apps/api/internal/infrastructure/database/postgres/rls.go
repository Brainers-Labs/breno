package postgres

import (
	"context"

	"github.com/google/uuid"
)

type orgCtxKey struct{}

// WithOrgID tags a context with the tenant whose rows the connection is allowed
// to see. When RLS enforcement is enabled, the pool reads this in BeforeAcquire
// and sets app.current_org before the connection is used, so the migration-023
// policies filter to this tenant. HTTP requests get it from the authenticated
// identity; background workers set it from the org that owns the work.
func WithOrgID(ctx context.Context, orgID uuid.UUID) context.Context {
	return context.WithValue(ctx, orgCtxKey{}, orgID)
}

// orgIDFromContext returns the org UUID string for the RLS GUC, or "" when the
// context carries no org (which, under RLS, fails closed — no rows visible).
func orgIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(orgCtxKey{}).(uuid.UUID); ok && v != uuid.Nil {
		return v.String()
	}
	return ""
}

// OrgIDFromContext exposes the tenant the context is scoped to — the same
// value the RLS pool hook uses — for repositories that add app-layer org
// filters as the first line of defense. ok is false when no org is set.
func OrgIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	v, ok := ctx.Value(orgCtxKey{}).(uuid.UUID)
	return v, ok && v != uuid.Nil
}
