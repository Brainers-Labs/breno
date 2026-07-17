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
	// lookup returns (flag, found).
	lookup(ctx context.Context, orgID, flagKey string) (flag, bool)
	// orgPlan returns the org's plan ("free"|"basic"|"pro"), or "" when it
	// cannot be determined.
	orgPlan(ctx context.Context, orgID string) string
}

// flag is a resolved feature_flags row.
type flag struct {
	enabled bool
	pct     int
	// minPlan is the lowest plan the feature is offered on; empty means every
	// plan, which is what a flag with no plan requirement gets.
	minPlan string
}

// planRank orders the plans for gating. Personal ships free→pro and
// organization ships basic→pro; ranking them on one scale lets a flag say
// "paid only" (basic) or "top tier only" (pro) across both editions.
var planRank = map[string]int{
	"free":  0,
	"basic": 1,
	"pro":   2,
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
// is on only for orgs whose stable hash falls under the threshold, and a flag
// carrying a minimum plan is off for orgs below it. Unknown flags are off
// (fail closed).
func (s *Service) IsEnabled(ctx context.Context, orgID, flagKey string) bool {
	f, found := s.store.lookup(ctx, orgID, flagKey)
	if !found {
		// Global default.
		f, found = s.store.lookup(ctx, "", flagKey)
	}
	if !found {
		return false
	}
	return f.enabled && s.planAllows(ctx, orgID, f.minPlan) && inRollout(orgID, flagKey, f.pct)
}

// planAllows reports whether the org's plan reaches the flag's minimum.
//
// It fails closed: a flag that is sold as part of a plan must not switch on
// because the plan could not be read.
func (s *Service) planAllows(ctx context.Context, orgID, minPlan string) bool {
	if minPlan == "" {
		return true
	}
	required, ok := planRank[minPlan]
	if !ok {
		return false
	}
	actual, ok := planRank[s.store.orgPlan(ctx, orgID)]
	if !ok {
		return false
	}
	return actual >= required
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

func (p *pgStore) lookup(ctx context.Context, orgID, flagKey string) (flag, bool) {
	if p.pool == nil {
		return flag{}, false
	}
	var f flag
	var minPlan *string
	var err error
	if orgID == "" {
		err = p.pool.QueryRow(ctx,
			`SELECT enabled, rollout_percentage, min_plan FROM feature_flags WHERE key=$1 AND org_id IS NULL AND deleted_at IS NULL`,
			flagKey).Scan(&f.enabled, &f.pct, &minPlan)
	} else {
		err = p.pool.QueryRow(ctx,
			`SELECT enabled, rollout_percentage, min_plan FROM feature_flags WHERE key=$1 AND org_id=$2 AND deleted_at IS NULL`,
			flagKey, orgID).Scan(&f.enabled, &f.pct, &minPlan)
	}
	if err != nil {
		return flag{}, false
	}
	if minPlan != nil {
		f.minPlan = *minPlan
	}
	return f, true
}

func (p *pgStore) orgPlan(ctx context.Context, orgID string) string {
	if p.pool == nil || orgID == "" {
		return ""
	}
	var plan string
	if err := p.pool.QueryRow(ctx,
		`SELECT plan FROM organizations WHERE id=$1`, orgID).Scan(&plan); err != nil {
		return ""
	}
	return plan
}
