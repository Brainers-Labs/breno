package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

type ingestTestCounter struct {
	mu sync.Mutex
	n  map[string]int64
}

func (m *ingestTestCounter) Incr(_ context.Context, key string, _ time.Duration) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.n == nil {
		m.n = map[string]int64{}
	}
	m.n[key]++
	return m.n[key], nil
}

func limited(rl *RateLimiter, user, org uuid.UUID, path string) *httptest.ResponseRecorder {
	h := rl.Limit(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	req := httptest.NewRequest(http.MethodPost, path, nil)
	req = req.WithContext(types.ToContext(req.Context(), &types.RequestContext{Identity: &types.Identity{UserID: user, OrganizationID: org}}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// Adding knowledge one request per item is normal, so the calls that add it
// allow far more than an ordinary route's 20 a minute.
func TestLimit_AddingKnowledgeAllowsMoreThanOrdinaryRoutes(t *testing.T) {
	rl := NewRateLimiterWithStore(&ingestTestCounter{}, nil)
	user, org := uuid.New(), uuid.New()
	for i := 1; i <= 100; i++ {
		if rec := limited(rl, user, org, "/api/v1/documents/upload"); rec.Code != http.StatusOK {
			t.Fatalf("upload %d refused with %d; the cap for adding notes is %d a minute", i, rec.Code, ingestEndpointLimit)
		}
	}
	rec := limited(rl, user, org, "/api/v1/documents/upload")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("upload 101 = %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("a 429 must say how long to wait")
	}
}

func TestLimit_OrdinaryRoutesKeepTheLowerCap(t *testing.T) {
	rl := NewRateLimiterWithStore(&ingestTestCounter{}, nil)
	user, org := uuid.New(), uuid.New()
	for i := 1; i <= 20; i++ {
		if rec := limited(rl, user, org, "/api/v1/me"); rec.Code != http.StatusOK {
			t.Fatalf("request %d refused with %d", i, rec.Code)
		}
	}
	if rec := limited(rl, user, org, "/api/v1/me"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("request 21 = %d, want 429", rec.Code)
	}
}

func TestEndpointLimitFor(t *testing.T) {
	for _, p := range []string{"/api/v1/documents/upload", "/api/v1/documents/upload/bulk", "/api/v1/documents/capture", "/api/v1/documents/capture/bulk"} {
		if endpointLimitFor(p) != ingestEndpointLimit {
			t.Errorf("%s: want the ingest cap", p)
		}
	}
	for _, p := range []string{"/api/v1/documents", "/api/v1/documents/upload/token", "/api/v1/chat"} {
		if endpointLimitFor(p) != defaultEndpointLimit {
			t.Errorf("%s: want the default cap", p)
		}
	}
}
