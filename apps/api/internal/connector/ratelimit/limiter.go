package ratelimit

import (
	"context"
	"log/slog"
	"math"
	"time"

	"company-brain/api/internal/observability/metrics"
)

// Scope names used in metrics and refusals.
const (
	ScopeGlobal = "global"
	ScopeOrg    = "org"
)

// Config wires a Limiter.
type Config struct {
	// Limits resolves a provider's budget. A provider that resolves to a
	// PerMinute of zero is not budgeted at all — an unregistered provider, or
	// one whose manifest declares no limit.
	Limits func(provider string) Limits
	// GlobalFanout sets the deployment-wide ceiling as a multiple of one
	// workspace's allowance: with 8, every workspace on the deployment together
	// may make eight times what a single one may. It is an assumption about how
	// many workspaces sync at once, not a published figure, and it is
	// deliberately generous — the per-workspace bucket is the one meant to bind
	// first. Zero omits the global bucket entirely, leaving each workspace
	// capped only by its own allowance.
	GlobalFanout float64
	// Log receives the reason a booking failed when Redis did (see Reserve).
	Log *slog.Logger
	// Now overrides the clock. Tests use it; production leaves it nil.
	Now func() time.Time
}

// Limiter books provider API calls against per-provider budgets.
type Limiter struct {
	store        Store
	limits       func(provider string) Limits
	globalFanout float64
	log          *slog.Logger
	now          func() time.Time
}

// New builds a Limiter over a store.
func New(store Store, cfg Config) *Limiter {
	log := cfg.Log
	if log == nil {
		log = slog.Default()
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	fanout := cfg.GlobalFanout
	if fanout < 0 {
		fanout = 0
	}
	limits := cfg.Limits
	if limits == nil {
		limits = func(string) Limits { return Limits{} }
	}
	return &Limiter{store: store, limits: limits, globalFanout: fanout, log: log, now: now}
}

// Reserve books one provider call for a workspace.
//
// It returns zero when the call may be made now, or how long until one may be —
// in which case the call was NOT booked and must not be made. The caller
// defers its job rather than sleeping on a worker slot; a wait short enough to
// be worth waiting out is the caller's decision, not this package's.
//
// A store failure is deliberately invisible here: it is logged and counted, and
// the call is allowed. Failing closed would mean a Redis blip stops every
// connector in every workspace from syncing, turning a cache outage into a
// data-freshness outage. A budget is a protection against being rude to a
// provider, not a correctness gate.
func (l *Limiter) Reserve(ctx context.Context, provider, orgID string) time.Duration {
	lim := l.limits(provider)
	if lim.PerMinute <= 0 {
		return 0
	}
	buckets := l.bucketsFor(provider, orgID, lim)

	res, err := l.store.Take(ctx, buckets, 1, l.now())
	if err != nil {
		metrics.CountSyncBudget(provider, "", "error")
		l.log.Warn("request budget unavailable; allowing the provider call",
			slog.String("provider", provider), slog.Any("error", err))
		return 0
	}
	if res.Granted {
		metrics.CountSyncBudget(provider, "", "granted")
		return 0
	}
	metrics.CountSyncBudget(provider, res.Scope, "waited")
	metrics.ObserveSyncBudgetWait(provider, res.Scope, res.Wait.Seconds())
	return res.Wait
}

// bucketsFor lays out the buckets a call is charged against: the workspace's
// own allowance, and — unless the fan-out is zero — a deployment-wide ceiling
// above it. The org bucket is first so that a refusal names the limit the
// workspace actually hit; the global bucket is the rarer, blunter constraint,
// and naming it only when it is genuinely the binding one is what tells an
// operator whether to raise a limit or spread the load.
func (l *Limiter) bucketsFor(provider, orgID string, lim Limits) []Bucket {
	rate := lim.PerMinute / 60
	burst := lim.Burst
	if burst <= 0 {
		// No declared burst: one second's worth, the strict reading of a rate
		// limit. Providers that publish a burst set one.
		burst = math.Max(1, rate)
	}
	buckets := []Bucket{{
		Key:        OrgBucketKey(provider, orgID),
		RatePerSec: rate,
		Burst:      burst,
		Scope:      ScopeOrg,
	}}
	if l.globalFanout > 0 {
		buckets = append(buckets, Bucket{
			Key:        GlobalBucketKey(provider),
			RatePerSec: rate * l.globalFanout,
			Burst:      burst * l.globalFanout,
			Scope:      ScopeGlobal,
		})
	}
	return buckets
}

// LimitsFromManifestValues builds Limits from a provider manifest's declared
// rate limits, the shape every provider in the catalog already carries. The
// declared requests-per-minute is a per-workspace figure (see
// domain.RateLimitConfig), which is what Limits.PerMinute means.
func LimitsFromManifestValues(requestsPerMin, burstSize int) Limits {
	return Limits{PerMinute: float64(requestsPerMin), Burst: float64(burstSize)}
}
