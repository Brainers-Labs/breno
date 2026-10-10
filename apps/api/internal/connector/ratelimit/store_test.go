package ratelimit

import (
	"context"
	"testing"
	"time"
)

func TestMemoryStore_AllOrNothing(t *testing.T) {
	base := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	store := newMemoryStore()
	ctx := context.Background()

	// The workspace bucket has a single token; the global one has plenty. A call
	// that needs both must not spend the global token while being refused on the
	// workspace one — that would leak budget on every refusal, and a workspace
	// that hits its own cap does so repeatedly.
	buckets := []Bucket{
		{Key: "org", RatePerSec: 1, Burst: 1, Scope: ScopeOrg},
		{Key: "global", RatePerSec: 1, Burst: 100, Scope: ScopeGlobal},
	}

	if res, err := store.Take(ctx, buckets, 1, base); err != nil || !res.Granted {
		t.Fatalf("first take = %+v, %v; want granted", res, err)
	}
	res, err := store.Take(ctx, buckets, 1, base)
	if err != nil {
		t.Fatalf("second take: %v", err)
	}
	if res.Granted {
		t.Fatal("second take was granted; the workspace bucket held one token")
	}
	if res.Scope != ScopeOrg {
		t.Errorf("scope = %q, want %q", res.Scope, ScopeOrg)
	}
	if res.Wait != time.Second {
		t.Errorf("wait = %v, want 1s", res.Wait)
	}
	if got := store.buckets["global"].Tokens; got != 99 {
		t.Errorf("the global bucket holds %v tokens, want 99: a refused call must charge nothing", got)
	}
}

// A bucket that is never granted must still refill, or a refusal would be
// permanent: the state has to be written back on the refusal path too.
func TestMemoryStore_ARefusalStillRefills(t *testing.T) {
	base := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	store := newMemoryStore()
	ctx := context.Background()
	buckets := []Bucket{{Key: "org", RatePerSec: 1, Burst: 1, Scope: ScopeOrg}}

	if res, _ := store.Take(ctx, buckets, 1, base); !res.Granted {
		t.Fatal("first take refused")
	}
	if res, _ := store.Take(ctx, buckets, 1, base); res.Granted {
		t.Fatal("second take granted out of an empty bucket")
	}
	res, _ := store.Take(ctx, buckets, 1, base.Add(time.Second))
	if !res.Granted {
		t.Errorf("take after one second = %+v; the refill was not kept on the refusal", res)
	}
}

// The refusal reports the longest wait, because a call needs a token in every
// bucket and the longest wait is the earliest it can go through.
func TestMemoryStore_ReportsTheLongestWait(t *testing.T) {
	base := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	store := newMemoryStore()
	ctx := context.Background()

	// Near-full at 10/s (10ms short) versus empty at 1/s (a full second short).
	buckets := []Bucket{
		{Key: "org", RatePerSec: 10, Burst: 1, Scope: ScopeOrg},
		{Key: "global", RatePerSec: 1, Burst: 1, Scope: ScopeGlobal},
	}
	store.buckets["org"] = TokenState{Tokens: 0.9, UpdatedAt: base}
	store.buckets["global"] = TokenState{Tokens: 0, UpdatedAt: base}

	res, err := store.Take(ctx, buckets, 1, base)
	if err != nil {
		t.Fatalf("take: %v", err)
	}
	if res.Granted {
		t.Fatal("granted; both buckets were below the cost")
	}
	if res.Scope != ScopeGlobal {
		t.Errorf("scope = %q, want %q (1s beats 10ms)", res.Scope, ScopeGlobal)
	}
	if res.Wait != time.Second {
		t.Errorf("wait = %v, want 1s", res.Wait)
	}
}

func TestMemoryStore_EmptyBucketSetIsGranted(t *testing.T) {
	res, err := newMemoryStore().Take(context.Background(), nil, 1, time.Now())
	if err != nil || !res.Granted {
		t.Errorf("take over no buckets = %+v, %v; want granted", res, err)
	}
}
