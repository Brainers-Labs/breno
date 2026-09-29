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

// ScopeToOrg returns a context whose connections are scoped to orgID for
// row-level security — unless ctx is already scoped (an HTTP request carries
// the caller's org), in which case the existing scope wins. That keeps RLS a
// real second line of defense for requests (a repository asked for another
// org's rows still sees nothing) while letting background work that carries
// no request context reach the org it is working on.
//
// Code that must deliberately read another workspace after its own
// authorization checks (e.g. a consented context bridge) uses WithOrgID.
func ScopeToOrg(ctx context.Context, orgID uuid.UUID) context.Context {
	if _, ok := OrgIDFromContext(ctx); ok || orgID == uuid.Nil {
		return ctx
	}
	return WithOrgID(ctx, orgID)
}
