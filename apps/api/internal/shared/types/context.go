package types

import (
	"context"
	"github.com/google/uuid"
)

type contextKey string

const requestContextKey contextKey = "request_context"

type Role struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
}

type Identity struct {
	UserID           uuid.UUID           `json:"user_id"`
	OrganizationID   uuid.UUID           `json:"organization_id"`
	Roles            []Role              `json:"roles"`
	Permissions      map[string]struct{} `json:"permissions"`
	SessionID        uuid.UUID           `json:"session_id"`
	IsSuperAdmin     bool                `json:"is_super_admin"`
	IsServiceAccount bool                `json:"is_service_account"`
	// APIToken is set when the request authenticated with a personal access
	// token (sirmx_mcp_*) instead of a signed-in session. Handlers use it to
	// apply the narrower token rules (e.g. a token may only edit its owner's
	// own notes).
	APIToken *APITokenRef `json:"api_token,omitempty"`
}

// APITokenRef identifies the personal access token behind a request.
type APITokenRef struct {
	ID     string   `json:"id"`
	Scopes []string `json:"scopes"`
	// Scope is the scope the current route required.
	Scope string `json:"scope"`
}

// RequestContext represents standard metadata attributes carried across layers
type RequestContext struct {
	RequestID string    `json:"request_id"`
	UserID    string    `json:"user_id,omitempty"`
	TraceID   string    `json:"trace_id,omitempty"`
	Identity  *Identity `json:"identity,omitempty"`
}

// ToContext embeds the RequestContext into a standard context
func ToContext(ctx context.Context, reqCtx *RequestContext) context.Context {
	return context.WithValue(ctx, requestContextKey, reqCtx)
}

// FromContext extracts the RequestContext from a standard context, or returns a blank one
func FromContext(ctx context.Context) *RequestContext {
	if val, ok := ctx.Value(requestContextKey).(*RequestContext); ok {
		return val
	}
	return &RequestContext{}
}
