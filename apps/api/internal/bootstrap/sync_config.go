package bootstrap

import (
	"os"
	"strconv"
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
type syncSettings struct {
	pool       connApp.WorkerPoolConfig
	queue      connInfra.QueueConfig
	sched      connSched.Config
	maxBatches int
	debounce   time.Duration
}

func loadSyncSettings() syncSettings {
	lease := envDuration("SYNC_LEASE", 2*time.Minute)
	renew := lease / 4
	return syncSettings{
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
