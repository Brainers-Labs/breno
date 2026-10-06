package search

import (
	"context"

	"company-brain/api/internal/domain/search"
	"company-brain/api/internal/governance/access"
)

// callerOf is the reader a structured query is bound to — every retrieval
// arm applies access.DocReadPredicate (spaces AND sensitivity) for it.
func callerOf(sq *search.StructuredQuery) access.Caller {
	return access.Caller{OrgID: sq.OrgID, UserID: sq.UserID, RoleIDs: sq.RoleIDs}
}

// BindCaller binds the request's reader (access.FromContext) to sq, so HTTP
// and MCP entry points share one source for user + role ids.
func BindCaller(ctx context.Context, sq *search.StructuredQuery) {
	c := access.FromContext(ctx)
	sq.UserID = c.UserID
	sq.RoleIDs = c.RoleIDs
}
