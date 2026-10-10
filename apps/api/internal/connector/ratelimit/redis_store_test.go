package ratelimit

import (
	"context"
	"os"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// The Redis store enforces the policy and the memory store documents it: the
// same arithmetic written twice, in two languages, which is a thing to be
// suspicious of. This drives both through one scripted sequence with one clock
// and requires them to agree at every step, so a change to either that is not
// mirrored in the other fails here rather than in production.
//
// Requires Redis at TEST_REDIS_ADDR (default localhost:6379); skipped otherwise.
func TestRedisStore_AgreesWithTheReferenceImplementation(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6379"
	}
	client := goredis.NewClient(&goredis.Options{Addr: addr})
	defer client.Close()
	if err := client.Ping(context.Background()).Err(); err != nil {
		t.Skipf("no Redis at %s: %v", addr, err)
	}
	ctx := context.Background()

	rs, err := NewRedisStore(client)
	if err != nil {
		t.Fatalf("NewRedisStore: %v", err)
	}
	keys := []string{
		"cb:rl:budget:test:org:" + t.Name(),
		"cb:rl:budget:test:global:" + t.Name(),
	}
	defer client.Del(ctx, keys...)

	buckets := []Bucket{
		{Key: keys[0], RatePerSec: 2, Burst: 3, Scope: ScopeOrg},
		{Key: keys[1], RatePerSec: 4, Burst: 6, Scope: ScopeGlobal},
	}
	mem := newMemoryStore()

	base := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	// Each step is (seconds since the previous step, cost). Whole seconds and
	// evenly dividing rates keep the two implementations' float arithmetic
	// bit-identical, so an inequality here means the POLICY differs.
	steps := []struct {
		advance time.Duration
		cost    float64
	}{
		{0, 1}, {0, 1}, {0, 1}, // drain the 3-token burst
		{0, 1},                // refused
		{1 * time.Second, 1},  // one token back
		{0, 1},                // refused again
		{5 * time.Second, 6},  // heavily over budget
		{10 * time.Second, 1}, // idle, refilled
		{0, 1}, {0, 1}, {0, 1},
		{0, 1}, // refused
		{0, 1}, // refused again identically: the refusal wrote its state back
	}
	at := base
	for i, step := range steps {
		at = at.Add(step.advance)
		gotRedis, err := rs.Take(ctx, buckets, step.cost, at)
		if err != nil {
			t.Fatalf("step %d: redis take: %v", i, err)
		}
		gotMem, err := mem.Take(ctx, buckets, step.cost, at)
		if err != nil {
			t.Fatalf("step %d: memory take: %v", i, err)
		}
		if gotRedis != gotMem {
			t.Fatalf("step %d (%v, cost %v): redis = %+v, memory = %+v",
				i, step.advance, step.cost, gotRedis, gotMem)
		}
	}
}

// A Redis key must not outlive its usefulness: the state is dropped once the
// bucket would have refilled, so an idle provider does not accumulate one key
// per workspace forever.
func TestRedisStore_SetsAnExpiry(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6379"
	}
	client := goredis.NewClient(&goredis.Options{Addr: addr})
	defer client.Close()
	if err := client.Ping(context.Background()).Err(); err != nil {
		t.Skipf("no Redis at %s: %v", addr, err)
	}
	ctx := context.Background()

	rs, err := NewRedisStore(client)
	if err != nil {
		t.Fatalf("NewRedisStore: %v", err)
	}
	key := "cb:rl:budget:test:expiry:" + t.Name()
	defer client.Del(ctx, key)

	b := Bucket{Key: key, RatePerSec: 1, Burst: 5, Scope: ScopeOrg}
	if _, err := rs.Take(ctx, []Bucket{b}, 1, time.Now()); err != nil {
		t.Fatalf("take: %v", err)
	}
	ttl, err := client.TTL(ctx, key).Result()
	if err != nil {
		t.Fatalf("ttl: %v", err)
	}
	want := ttlFor(b.RatePerSec, b.Burst)
	if ttl <= 0 || ttl > want {
		t.Errorf("ttl = %v, want 0 < ttl <= %v", ttl, want)
	}
}

func TestNewRedisStore_RefusesANilClient(t *testing.T) {
	if _, err := NewRedisStore(nil); err == nil {
		t.Error("NewRedisStore(nil) returned no error; a budget that silently does nothing looks like protection and is not")
	}
}
