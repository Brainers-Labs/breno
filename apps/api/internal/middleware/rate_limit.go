package middleware

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"company-brain/api/internal/infrastructure/database/redis"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
)

// incrWindowScript atomically increments a counter and sets its expiry only
// when the key is first created, so the window cannot be extended by later
// requests (the INCR-then-EXPIRE race in the previous implementation).
const incrWindowScript = `
local count = redis.call('INCR', KEYS[1])
if count == 1 then
	redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return count
`

type RateLimiter struct {
	redisClient *redis.Client
	// store, when set, replaces Redis as the window counter (tests and
	// single-process tools). Production uses Redis.
	store CounterStore
	log   *slog.Logger
}

// CounterStore increments a fixed-window counter: the first increment of a
// key starts its window.
type CounterStore interface {
	Incr(ctx context.Context, key string, window time.Duration) (int64, error)
}

// NewRateLimiterWithStore builds a limiter over a custom counter store.
func NewRateLimiterWithStore(store CounterStore, log *slog.Logger) *RateLimiter {
	if log == nil {
		log = slog.Default()
	}
	return &RateLimiter{store: store, log: log}
}

func NewRateLimiter(redisClient *redis.Client, log *slog.Logger) *RateLimiter {
	if log == nil {
		log = slog.Default()
	}
	return &RateLimiter{redisClient: redisClient, log: log}
}

// count runs the atomic increment; ok is false when Redis is unavailable.
func (l *RateLimiter) count(ctx context.Context, key string, window time.Duration) (int64, bool) {
	if l == nil {
		return 0, false
	}
	if l.store != nil {
		n, err := l.store.Incr(ctx, key, window)
		return n, err == nil
	}
	if l.redisClient == nil || l.redisClient.Client == nil {
		return 0, false
	}
	res, err := l.redisClient.Client.Eval(ctx, incrWindowScript, []string{key}, window.Milliseconds()).Int64()
	if err != nil {
		return 0, false
	}
	return res, true
}

// clientIP prefers the leftmost X-Forwarded-For entry (set by our reverse
// proxy) and falls back to the socket address.
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if idx := strings.IndexByte(xff, ','); idx >= 0 {
			return strings.TrimSpace(xff[:idx])
		}
		return strings.TrimSpace(xff)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// LimitAuth protects unauthenticated endpoints (login, refresh, webhooks)
// with a per-IP window. It fails CLOSED: if Redis is down we refuse
// anonymous traffic rather than expose credential endpoints to brute force
// (DEC-004 in the decision log).
func (l *RateLimiter) LimitAuth(limit int64, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := "rl:ip:" + r.URL.Path + ":" + clientIP(r)
			count, ok := l.count(r.Context(), key, window)
			if !ok {
				l.log.Error("rate limiter unavailable — refusing unauthenticated request", "path", r.URL.Path)
				response.Error(w, http.StatusServiceUnavailable, "RATE_LIMITER_UNAVAILABLE", "Service temporarily unavailable", nil)
				return
			}
			if count > limit {
				response.Error(w, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Too many attempts, slow down", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

const (
	userLimitPerMinute = 120
	orgLimitPerMinute  = 600
	// defaultEndpointLimit is the per-user, per-endpoint cap for ordinary routes.
	defaultEndpointLimit = 20
	// ingestEndpointLimit is for the calls that add knowledge. Adding notes,
	// files or links one request each is the normal way to add many, and the
	// default cap refused the 21st item in a minute.
	ingestEndpointLimit = 100
)

// endpointLimitFor is the per-user requests-per-minute cap for one path.
func endpointLimitFor(path string) int64 {
	switch path {
	case "/api/v1/documents/upload",
		"/api/v1/documents/upload/bulk",
		"/api/v1/documents/capture",
		"/api/v1/documents/capture/bulk":
		return ingestEndpointLimit
	}
	return defaultEndpointLimit
}

// Limit applies per-user, per-org, and per-endpoint windows to
// authenticated traffic. It fails OPEN with a warning: an unavailable
// limiter should not take down read traffic for logged-in users (DEC-004).
func (l *RateLimiter) Limit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqCtx := types.FromContext(r.Context())
		if reqCtx == nil || reqCtx.Identity == nil {
			next.ServeHTTP(w, r)
			return
		}

		identity := reqCtx.Identity
		endpoint := r.URL.Path
		ctx := r.Context()

		checks := []struct {
			key    string
			limit  int64
			window time.Duration
			msg    string
		}{
			{"rl:user:" + identity.UserID.String(), userLimitPerMinute, time.Minute, "User rate limit exceeded"},
			{"rl:org:" + identity.OrganizationID.String(), orgLimitPerMinute, time.Minute, "Organization rate limit exceeded"},
			{"rl:endpoint:" + endpoint + ":" + identity.UserID.String(), endpointLimitFor(endpoint), time.Minute, "Endpoint request limit exceeded"},
		}

		for _, c := range checks {
			count, ok := l.count(ctx, c.key, c.window)
			if !ok {
				l.log.Warn("rate limiter unavailable — allowing authenticated request", "path", endpoint)
				break
			}
			if count > c.limit {
				// Tells a client how long to back off; the window is the
				// longest it can be.
				w.Header().Set("Retry-After", strconv.Itoa(int(c.window/time.Second)))
				response.Error(w, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", c.msg, nil)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}
