package integration

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"company-brain/api/internal/cluster"
)

// TestLeader_OnlyOneRunsPerTick is the H2.6 correctness proof: with two
// "replicas" (two Leader instances on the same pool) calling DoIfLeader for
// the same key concurrently, at most one runs the work per contended tick.
// This is what makes the AI worker and connector scheduler safe under
// replicas > 1.
func TestLeader_OnlyOneRunsPerTick(t *testing.T) {
	pool := outboxTestPool(t) // reuses TEST_PG_DSN skip helper
	ctx := context.Background()

	const key = int64(0x4242_9999)
	replicaA := cluster.NewLeader(pool)
	replicaB := cluster.NewLeader(pool)

	var concurrent int32
	var maxConcurrent int32
	var ran int32

	work := func() {
		c := atomic.AddInt32(&concurrent, 1)
		for {
			m := atomic.LoadInt32(&maxConcurrent)
			if c <= m || atomic.CompareAndSwapInt32(&maxConcurrent, m, c) {
				break
			}
		}
		atomic.AddInt32(&ran, 1)
		// hold the "work" briefly so a genuine overlap would be observed
		for i := 0; i < 1000; i++ {
			_ = i
		}
		atomic.AddInt32(&concurrent, -1)
	}

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); replicaA.DoIfLeader(ctx, key, work) }()
		go func() { defer wg.Done(); replicaB.DoIfLeader(ctx, key, work) }()
	}
	wg.Wait()

	if maxConcurrent > 1 {
		t.Fatalf("two replicas ran the leader-gated work simultaneously (max concurrency %d)", maxConcurrent)
	}
	if ran == 0 {
		t.Fatal("leader-gated work never ran; expected the lock holder to execute")
	}
}
