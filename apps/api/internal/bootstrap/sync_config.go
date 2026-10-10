package bootstrap

import (
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	connApp "company-brain/api/internal/connector/application"
	connInfra "company-brain/api/internal/connector/infrastructure"
	connSched "company-brain/api/internal/connector/scheduler"
)

// syncSettings is the connector sync queue's configuration (env):
//
//	SYNC_WORKERS              jobs run at once per replica        (8)
//	SYNC_JOB_TIMEOUT          one batch's time limit              (30m)
//	SYNC_TENANT_CAP           jobs one workspace runs at once     (4)
//	SYNC_PROVIDER_CAP         jobs one provider runs at once      (16)
//	SYNC_LEASE                claim lease (renewed while running) (2m)
//	SYNC_MAX_ATTEMPTS         attempts before a job fails         (5)
//	SYNC_MAX_BATCHES          backfill batches per job            (1000)
//	SYNC_SCHEDULER_INTERVAL   scheduler tick                      (15s)
//	SYNC_LOG_RETENTION_DAYS   sync log retention, 0 = keep        (30)
//	SYNC_JOB_RETENTION_DAYS   finished job retention, 0 = keep    (90)
//	SYNC_WEBHOOK_DEBOUNCE     webhook → sync debounce             (5s)
//	SYNC_REQUEST_BUDGET       bound provider request rates        (true)
//	SYNC_BUDGET_GLOBAL_FANOUT deployment ceiling, × one workspace  (8)
//	SYNC_BUDGET_LIMITS        per-provider override, "p=n,p=n"    (none)
type syncSettings struct {
	pool       connApp.WorkerPoolConfig
	queue      connInfra.QueueConfig
	sched      connSched.Config
	maxBatches int
	debounce   time.Duration
	// budget bounds how fast the sync path calls each provider's API (9A).
	budgetEnabled bool
	// budgetGlobalFanout sets the deployment-wide ceiling as a multiple of one
	// workspace's allowance. 0 leaves each workspace capped only by its own.
	budgetGlobalFanout float64
	// budgetLimits overrides a provider's declared per-workspace limit, in
	// requests per minute. The declared limits are deliberately conservative
	// and a real deployment may know its own tier better.
	budgetLimits map[string]float64
}

func loadSyncSettings(log *slog.Logger) syncSettings {
	lease := envDuration("SYNC_LEASE", 2*time.Minute)
	renew := lease / 4
	return syncSettings{
		budgetEnabled:      envBool("SYNC_REQUEST_BUDGET", true),
		budgetGlobalFanout: envFloatAtLeast("SYNC_BUDGET_GLOBAL_FANOUT", 8, 0),
		budgetLimits:       envLimitOverrides("SYNC_BUDGET_LIMITS", log),
		pool: connApp.WorkerPoolConfig{
			Workers:    envInt("SYNC_WORKERS", 8),
			JobTimeout: envDuration("SYNC_JOB_TIMEOUT", 30*time.Minute),
			LeaseRenew: renew,
		},
		queue: connInfra.QueueConfig{
			Lease:       lease,
			TenantCap:   envInt("SYNC_TENANT_CAP", 4),
			ProviderCap: envInt("SYNC_PROVIDER_CAP", 16),
			MaxAttempts: envInt("SYNC_MAX_ATTEMPTS", 5),
		},
		sched: connSched.Config{
			Every:        envDuration("SYNC_SCHEDULER_INTERVAL", 15*time.Second),
			LogRetention: time.Duration(envInt("SYNC_LOG_RETENTION_DAYS", 30)) * 24 * time.Hour,
			JobRetention: time.Duration(envInt("SYNC_JOB_RETENTION_DAYS", 90)) * 24 * time.Hour,
		},
		maxBatches: envInt("SYNC_MAX_BATCHES", 1000),
		debounce:   envDuration("SYNC_WEBHOOK_DEBOUNCE", 5*time.Second),
	}
}

// envFloatAtLeast parses a float that is allowed to be zero (unlike envFloat,
// whose callers mean "a positive quantity or the default"): a fan-out of zero
// is a decision to omit the deployment-wide bucket, not a missing value.
func envFloatAtLeast(key string, def, min float64) float64 {
	if f, err := strconv.ParseFloat(os.Getenv(key), 64); err == nil && f >= min {
		return f
	}
	return def
}

func envInt(key string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(key)); err == nil && n >= 0 {
		return n
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(os.Getenv(key)); err == nil && d > 0 {
		return d
	}
	return def
}

func envBool(key string, def bool) bool {
	if b, err := strconv.ParseBool(os.Getenv(key)); err == nil {
		return b
	}
	return def
}

// envLimitOverrides parses "provider=requests_per_minute" pairs, comma
// separated. A malformed entry is logged and skipped rather than dropped in
// silence: an override that does not take effect is a limit an operator
// believes they raised.
func envLimitOverrides(key string, log *slog.Logger) map[string]float64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil
	}
	out := map[string]float64{}
	for _, pair := range strings.Split(raw, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		name, value, ok := strings.Cut(pair, "=")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !ok || name == "" {
			log.Warn("ignoring a malformed request-budget override; expected provider=per_minute",
				slog.String("env", key), slog.String("entry", pair))
			continue
		}
		perMin, err := strconv.ParseFloat(value, 64)
		if err != nil || perMin <= 0 {
			log.Warn("ignoring a request-budget override with an unusable rate",
				slog.String("env", key), slog.String("entry", pair))
			continue
		}
		out[strings.ToLower(name)] = perMin
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
