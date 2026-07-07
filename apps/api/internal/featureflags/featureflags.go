// Package featureflags evaluates per-org feature flags for progressive
// delivery (H5.3): an org-specific row overrides the global default, and a
// rollout percentage lets a feature be dialed 0→100% by hashing the org id —
// deterministic, so an org's membership in a rollout is stable.
package featureflags

import (
	"context"
	"hash/fnv"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Store interface {
	// lookup returns (enabled, rolloutPct, found).
	lookup(ctx context.Context, orgID, flagKey string) (bool, int, bool)
}

type Service struct {
	store Store
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{store: &pgStore{pool: pool}}
}

// NewServiceWithStore is for tests.
func NewServiceWithStore(s Store) *Service { return &Service{store: s} }

// IsEnabled resolves a flag for an org: org-specific override first, then the
// global default. A flag that exists but is enabled at a rollout percentage
// is on only for orgs whose stable hash falls under the threshold. Unknown
// flags are off (fail closed).
func (s *Service) IsEnabled(ctx context.Context, orgID, flagKey string) bool {
	// Org-specific row wins.
	if enabled, pct, found := s.store.lookup(ctx, orgID, flagKey); found {
		return enabled && inRollout(orgID, flagKey, pct)
	}
	// Global default.
	if enabled, pct, found := s.store.lookup(ctx, "", flagKey); found {
		return enabled && inRollout(orgID, flagKey, pct)
	}
	return false
}

// inRollout returns true when the org falls within the rollout percentage for
// a flag. Deterministic per (org, flag): an org either is or isn't in the
// rollout, stably, and different flags roll out to different subsets.
func inRollout(orgID, flagKey string, pct int) bool {
	if pct >= 100 {
		return true
	}
	if pct <= 0 {
		return false
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(flagKey + ":" + orgID))
	return int(h.Sum32()%100) < pct
}

type pgStore struct{ pool *pgxpool.Pool }

func (p *pgStore) lookup(ctx context.Context, orgID, flagKey string) (bool, int, bool) {
	if p.pool == nil {
		return false, 0, false
	}
	var enabled bool
	var pct int
	var err error
	if orgID == "" {
		err = p.pool.QueryRow(ctx,
			`SELECT enabled, rollout_percentage FROM feature_flags WHERE key=$1 AND org_id IS NULL AND deleted_at IS NULL`,
			flagKey).Scan(&enabled, &pct)
	} else {
		err = p.pool.QueryRow(ctx,
			`SELECT enabled, rollout_percentage FROM feature_flags WHERE key=$1 AND org_id=$2 AND deleted_at IS NULL`,
			flagKey, orgID).Scan(&enabled, &pct)
	}
	if err != nil {
		return false, 0, false
	}
	return enabled, pct, true
}
