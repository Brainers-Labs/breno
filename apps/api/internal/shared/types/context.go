package types

import "context"

type contextKey string

const requestContextKey contextKey = "request_context"

// RequestContext represents standard metadata attributes carried across layers
type RequestContext struct {
	RequestID string `json:"request_id"`
	UserID    string `json:"user_id,omitempty"`
	TraceID   string `json:"trace_id,omitempty"`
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
