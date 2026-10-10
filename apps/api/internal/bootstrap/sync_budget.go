package bootstrap

import (
	"log/slog"
	"sync"

	connApp "company-brain/api/internal/connector/application"
	"company-brain/api/internal/connector/ratelimit"
	goredis "github.com/redis/go-redis/v9"
)

// connectorBudget builds the per-provider request budget (9A).
//
// The limits come from the provider manifests' own declared rate limits, which
// every provider in the catalog already carries and which until now nothing
// consulted (docs/operations/SYNC_REQUEST_BUDGETS.md has the table and where
// the numbers come from). SYNC_BUDGET_LIMITS overrides any of them for a
// deployment that knows its own tier is higher.
func connectorBudget(
	reg *connApp.ConnectorRegistry,
	client goredis.UniversalClient,
	cfg syncSettings,
	log *slog.Logger,
) (*ratelimit.Limiter, error) {
	store, err := ratelimit.NewRedisStore(client)
	if err != nil {
		return nil, err
	}
	return ratelimit.New(store, ratelimit.Config{
		Limits:       providerLimits(reg, cfg.budgetLimits, log),
		GlobalFanout: cfg.budgetGlobalFanout,
		Log:          log,
	}), nil
}

// providerLimits answers "what is this provider's request budget?". The answer
// is a per-workspace one: the Limiter derives the deployment-wide ceiling from
// it using the configured fan-out.
//
// Memoized for two reasons: resolving a name constructs a fresh provider
// (the registry does that deliberately — providers hold per-connection state),
// and this runs on every sync batch, while the answer is fixed for the life of
// the process. A name that is not a registered provider resolves to no budget:
// Nango-backed connections sync through their native provider's name, which is
// registered, so an unknown name means a provider that genuinely has no
// declared limit rather than one we failed to look up.
func providerLimits(
	reg *connApp.ConnectorRegistry,
	overrides map[string]float64,
	log *slog.Logger,
) func(string) ratelimit.Limits {
	var mu sync.Mutex
	cache := map[string]ratelimit.Limits{}

	resolve := func(provider string) ratelimit.Limits {
		p, err := reg.Resolve(provider)
		if err != nil {
			return ratelimit.Limits{}
		}
		declared := p.Manifest().RateLimits
		if perMin, ok := overrides[provider]; ok {
			// The override replaces the rate, not the burst: the burst belongs
			// to the provider's own shape, not to how generous this deployment
			// is allowed to be.
			return ratelimit.Limits{PerMinute: perMin, Burst: float64(declared.BurstSize)}
		}
		return ratelimit.LimitsFromManifestValues(declared.RequestsPerMin, declared.BurstSize)
	}

	return func(provider string) ratelimit.Limits {
		mu.Lock()
		defer mu.Unlock()
		if l, ok := cache[provider]; ok {
			return l
		}
		l := resolve(provider)
		cache[provider] = l
		// Logged once per provider: the effective budget is otherwise only
		// visible in a metric after the fact, and it is the number an operator
		// needs when a workspace feels slow.
		if l.PerMinute > 0 {
			log.Info("provider request budget in effect",
				slog.String("provider", provider),
				slog.Float64("requests_per_minute", l.PerMinute),
				slog.Float64("burst", l.Burst))
		}
		return l
	}
}
