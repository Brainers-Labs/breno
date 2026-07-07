package integration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	goredis "github.com/redis/go-redis/v9"

	"company-brain/api/internal/infrastructure/database/redis"
	"company-brain/api/internal/middleware"
)

// TestIdempotency_ReplaysStoredResponse is the H4.3 acceptance test: two POSTs
// with the same Idempotency-Key run the handler once and return the same
// stored response the second time. Requires a live Redis (TEST_REDIS_ADDR,
// default localhost:6379); skipped otherwise.
func TestIdempotency_ReplaysStoredResponse(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6379"
	}
	rdb := goredis.NewClient(&goredis.Options{Addr: addr})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		t.Skipf("no Redis at %s: %v", addr, err)
	}
	defer rdb.Close()

	m := middleware.NewIdempotency(&redis.Client{Client: rdb})

	calls := 0
	h := m.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"created-once"}`))
	}))

	key := "itest-key-" + t.Name()
	rdb.Del(context.Background(), "idem:anon:/things:"+key)

	do := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/things", nil)
		req.Header.Set("Idempotency-Key", key)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	first := do()
	second := do()

	if calls != 1 {
		t.Fatalf("handler should run once for a repeated idempotency key, ran %d times", calls)
	}
	if first.Body.String() != second.Body.String() {
		t.Errorf("replayed response body differs: %q vs %q", first.Body.String(), second.Body.String())
	}
	if second.Header().Get("Idempotent-Replay") != "true" {
		t.Errorf("expected Idempotent-Replay header on the replayed response")
	}
}
