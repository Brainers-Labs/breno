package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"time"

	"company-brain/api/internal/infrastructure/database/redis"
	"company-brain/api/internal/shared/types"
)

// idempotencyTTL bounds how long a completed response is replayable.
const idempotencyTTL = 24 * time.Hour

// Idempotency replays the stored response for a repeated POST carrying the
// same Idempotency-Key (scoped per tenant + path), so a client retry after a
// network blip does not create a duplicate resource (H4.3). Keyless requests
// pass through unchanged.
type Idempotency struct {
	redis *redis.Client
}

func NewIdempotency(r *redis.Client) *Idempotency { return &Idempotency{redis: r} }

type storedResponse struct {
	Status int             `json:"status"`
	Body   json.RawMessage `json:"body"`
}

// captureWriter buffers the response so it can be both sent and stored.
type captureWriter struct {
	http.ResponseWriter
	status int
	buf    bytes.Buffer
}

func (w *captureWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *captureWriter) Write(b []byte) (int, error) {
	w.buf.Write(b)
	return w.ResponseWriter.Write(b)
}

func (m *Idempotency) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("Idempotency-Key")
		if key == "" || m.redis == nil || m.redis.Client == nil {
			next.ServeHTTP(w, r)
			return
		}

		// Scope the key to the tenant and path so keys cannot collide or be
		// replayed across orgs.
		org := "anon"
		if reqCtx := types.FromContext(r.Context()); reqCtx != nil && reqCtx.Identity != nil {
			org = reqCtx.Identity.OrganizationID.String()
		}
		cacheKey := "idem:" + org + ":" + r.URL.Path + ":" + key
		ctx := r.Context()

		if cached, err := m.redis.Client.Get(ctx, cacheKey).Result(); err == nil {
			var sr storedResponse
			if json.Unmarshal([]byte(cached), &sr) == nil {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Idempotent-Replay", "true")
				w.WriteHeader(sr.Status)
				_, _ = w.Write(sr.Body)
				return
			}
		}

		cw := &captureWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(cw, r)

		// Only cache successful, replayable outcomes.
		if cw.status >= 200 && cw.status < 300 {
			payload, _ := json.Marshal(storedResponse{Status: cw.status, Body: cw.buf.Bytes()})
			m.redis.Client.Set(context.Background(), cacheKey, payload, idempotencyTTL)
		}
	})
}
