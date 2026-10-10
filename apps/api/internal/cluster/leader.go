// Package cluster provides coordination primitives for running the API as
// more than one replica. Background singletons (the AI worker, the connector
// scheduler) are not safe to run on every replica — they would double-process
// jobs and double-fire syncs — so they gate their per-tick work on a
// Postgres advisory lock. Only the replica that wins the lock for a tick does
// the work; the others idle. HTTP request serving remains active-active.
package cluster

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Advisory-lock keys. Distinct per singleton so they elect independently.
const (
	KeyAIWorker       int64 = 0x4252_4149_0001
	KeyConnectorSched int64 = 0x4252_4149_0002
	KeyRoutines       int64 = 0x4252_4149_0003
	KeyIntegrations   int64 = 0x4252_4149_0004
	KeySecuritySweep  int64 = 0x4252_4149_0005
	KeyAutoTopUp      int64 = 0x4252_4149_0006
	KeyLegacyRelink   int64 = 0x4252_4149_0007
	KeyExportSweep    int64 = 0x4252_4149_0008
	KeyImportSweep    int64 = 0x4252_4149_0009
	KeyHygieneSweep   int64 = 0x4252_4149_000a
)

// Leader coordinates single-runner background work across replicas.
type Leader struct {
	pool *pgxpool.Pool
}

func NewLeader(pool *pgxpool.Pool) *Leader {
	return &Leader{pool: pool}
}

// DoIfLeader runs fn only if this replica can acquire the advisory lock for
// key right now; the lock is released as soon as fn returns. A single-replica
// deployment (pool == nil path guarded by callers) always runs.
func (l *Leader) DoIfLeader(ctx context.Context, key int64, fn func()) {
	if l == nil || l.pool == nil {
		fn() // no coordination available; single-runner assumed
		return
	}
	conn, err := l.pool.Acquire(ctx)
	if err != nil {
		return
	}
	defer conn.Release()

	var locked bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", key).Scan(&locked); err != nil || !locked {
		return // another replica holds the lock this tick
	}
	defer conn.Exec(ctx, "SELECT pg_advisory_unlock($1)", key)

	fn()
}
