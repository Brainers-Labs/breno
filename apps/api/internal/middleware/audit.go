package middleware

import (
	"context"
	"net/http"
	"time"
)

// AuditSink is the subset of the audit service the middleware needs. Kept as an
// interface so middleware doesn't import the platform package.
type AuditSink interface {
	Log(ctx context.Context, action, resourceType, resourceID string, before, after map[string]interface{}, outcome string, durationMs int, r *http.Request)
}

// AuditMiddleware records every state-changing request on the route groups it
// wraps. It exists because the PE surfaces (organizations, invitations, sharing,
// MCP tokens, meetings) mutate tenant state but had no audit trail — a security
// and compliance gap. Reads (GET/HEAD) are skipped; writes are logged with the
// actor (from the authenticated identity in context), the endpoint, and the
// outcome derived from the response status.
type AuditMiddleware struct {
	sink AuditSink
}

func NewAuditMiddleware(sink AuditSink) *AuditMiddleware {
	return &AuditMiddleware{sink: sink}
}

// For returns middleware that tags this group's writes with resourceType.
func (a *AuditMiddleware) For(resourceType string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Only mutations are auditable events; reads would just be noise.
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}
			start := time.Now()
			rw := NewResponseWriterWrapper(w)
			next.ServeHTTP(rw, r)

			outcome := "success"
			if rw.StatusCode >= 400 {
				outcome = "failure"
			}
			// action reads as "POST /api/v1/organizations/invitations". The audit
			// service fills in actor/org/user/ip from the request context.
			action := r.Method + " " + r.URL.Path
			a.sink.Log(r.Context(), action, resourceType, "", nil, nil, outcome, int(time.Since(start).Milliseconds()), r)
		})
	}
}
