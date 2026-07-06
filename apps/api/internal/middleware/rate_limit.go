package middleware

import (
	"context"
	"net/http"
	"time"

	"company-brain/api/internal/infrastructure/database/redis"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
)

type RateLimiter struct {
	redisClient *redis.Client
}

func NewRateLimiter(redisClient *redis.Client) *RateLimiter {
	return &RateLimiter{redisClient: redisClient}
}

func (l *RateLimiter) Limit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqCtx := types.FromContext(r.Context())
		if reqCtx == nil || reqCtx.Identity == nil {
			next.ServeHTTP(w, r)
			return
		}

		identity := reqCtx.Identity
		endpoint := r.URL.Path

		userKey := "rl:user:" + identity.UserID.String()
		orgKey := "rl:org:" + identity.OrganizationID.String()
		endpointKey := "rl:endpoint:" + endpoint + ":" + identity.UserID.String()

		ctx := r.Context()
		if l.redisClient != nil && l.redisClient.Client != nil {
			if !l.checkLimit(ctx, userKey, 60, time.Minute) {
				response.Error(w, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "User rate limit exceeded", nil)
				return
			}
			if !l.checkLimit(ctx, orgKey, 300, time.Minute) {
				response.Error(w, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Organization rate limit exceeded", nil)
				return
			}
			if !l.checkLimit(ctx, endpointKey, 20, time.Minute) {
				response.Error(w, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Endpoint request limit exceeded", nil)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

func (l *RateLimiter) checkLimit(ctx context.Context, key string, limit int64, duration time.Duration) bool {
	pipe := l.redisClient.Client.Pipeline()
	incr := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, duration)
	_, err := pipe.Exec(ctx)
	if err != nil {
		return true
	}
	return incr.Val() <= limit
}
