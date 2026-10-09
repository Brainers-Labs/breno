package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Connector sync queue metrics (M9): how much work waits, how late it
// starts, how long it runs, what fails, and how much knowledge it moves.
// Labels are bounded: provider names come from the registered catalog,
// kinds from the fixed object-type list, states/classes/outcomes are enums.
var (
	syncQueueDepth = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: "company_brain",
		Subsystem: "connector_sync",
		Name:      "queue_depth",
		Help:      "Sync jobs by queue state: due (queued, ready to run), deferred (queued, waiting for backoff/Retry-After/debounce), running.",
	}, []string{"state"})

	syncScheduleLag = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "company_brain",
		Subsystem: "connector_sync",
		Name:      "schedule_lag_seconds",
		Help:      "Time from a sync job becoming due to a worker claiming it.",
		Buckets:   []float64{0.5, 1, 5, 15, 30, 60, 120, 300, 600, 1800, 3600},
	}, []string{"trigger"})

	syncJobDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "company_brain",
		Subsystem: "connector_sync",
		Name:      "batch_duration_seconds",
		Help:      "Duration of one claimed sync batch, by provider and outcome (completed, partially_failed, failed, continued, retry, interrupted).",
		Buckets:   []float64{0.1, 0.5, 1, 5, 15, 30, 60, 300, 900, 1800},
	}, []string{"provider", "outcome"})

	syncJobsFinished = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "company_brain",
		Subsystem: "connector_sync",
		Name:      "jobs_finished_total",
		Help:      "Sync jobs that reached a final state, by provider and state.",
	}, []string{"provider", "state"})

	syncFailures = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "company_brain",
		Subsystem: "connector_sync",
		Name:      "failures_total",
		Help:      "Object-kind sync failures by provider, kind and error class (transient, rate_limited, permanent, auth).",
	}, []string{"provider", "kind", "class"})

	syncItems = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "company_brain",
		Subsystem: "connector_sync",
		Name:      "items_total",
		Help:      "Synced items applied to knowledge, by provider and outcome (created, updated, unchanged, trashed, skipped, failed).",
	}, []string{"provider", "outcome"})

	syncActiveWorkers = promauto.NewGauge(prometheus.GaugeOpts{
		Namespace: "company_brain",
		Subsystem: "connector_sync",
		Name:      "active_workers",
		Help:      "Sync workers on this replica currently running a job.",
	})

	syncReaped = promauto.NewCounter(prometheus.CounterOpts{
		Namespace: "company_brain",
		Subsystem: "connector_sync",
		Name:      "leases_reaped_total",
		Help:      "Running sync jobs whose lease lapsed (worker died or hung) and were re-queued or failed.",
	})

	syncEnqueued = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "company_brain",
		Subsystem: "connector_sync",
		Name:      "enqueued_total",
		Help:      "Sync jobs enqueued, by trigger (schedule, manual, webhook).",
	}, []string{"trigger"})

	// Request budget (9A). A rising "waited" share for one provider says the
	// deployment is asking that provider for more than its allowance, which is
	// either a limit to raise or a workspace to spread out — and it says so
	// before the provider starts refusing requests.
	syncRequestBudget = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "company_brain",
		Subsystem: "connector_sync",
		Name:      "request_budget_total",
		Help:      "Provider calls checked against a request budget, by provider, scope (global, org) and outcome (granted, waited, error).",
	}, []string{"provider", "scope", "outcome"})

	syncRequestBudgetWait = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "company_brain",
		Subsystem: "connector_sync",
		Name:      "request_budget_wait_seconds",
		Help:      "How long a provider call had to wait for request-budget tokens.",
		Buckets:   []float64{0.1, 0.5, 1, 5, 15, 30, 60, 300, 900, 3600},
	}, []string{"provider", "scope"})
)

// SetSyncQueueDepth reports the number of jobs in a queue state.
func SetSyncQueueDepth(state string, n int) { syncQueueDepth.WithLabelValues(state).Set(float64(n)) }

// ObserveSyncScheduleLag records how late a job started.
func ObserveSyncScheduleLag(trigger string, seconds float64) {
	if seconds < 0 {
		seconds = 0
	}
	syncScheduleLag.WithLabelValues(trigger).Observe(seconds)
}

// ObserveSyncBatch records one batch's duration and outcome.
func ObserveSyncBatch(provider, outcome string, seconds float64) {
	syncJobDuration.WithLabelValues(provider, outcome).Observe(seconds)
}

// CountSyncJobFinished records a job reaching a final state.
func CountSyncJobFinished(provider, state string) {
	syncJobsFinished.WithLabelValues(provider, state).Inc()
}

// CountSyncFailure records an object kind failing.
func CountSyncFailure(provider, kind, class string) {
	syncFailures.WithLabelValues(provider, kind, class).Inc()
}

// CountSyncItems records n items with an outcome.
func CountSyncItems(provider, outcome string, n int) {
	if n > 0 {
		syncItems.WithLabelValues(provider, outcome).Add(float64(n))
	}
}

// AddSyncActiveWorkers moves the busy-worker gauge by delta.
func AddSyncActiveWorkers(delta int) { syncActiveWorkers.Add(float64(delta)) }

// CountSyncLeasesReaped records reaped leases.
func CountSyncLeasesReaped(n int) {
	if n > 0 {
		syncReaped.Add(float64(n))
	}
}

// CountSyncEnqueued records a job enqueued.
func CountSyncEnqueued(trigger string, n int) {
	if n > 0 {
		syncEnqueued.WithLabelValues(trigger).Add(float64(n))
	}
}

// CountSyncBudget records a provider call checked against a request budget.
// scope is "global" or "org" when a call was made to wait, and empty
// otherwise.
func CountSyncBudget(provider, scope, outcome string) {
	syncRequestBudget.WithLabelValues(provider, scope, outcome).Inc()
}

// ObserveSyncBudgetWait records how long a call waited for budget tokens.
func ObserveSyncBudgetWait(provider, scope string, seconds float64) {
	if seconds < 0 {
		seconds = 0
	}
	syncRequestBudgetWait.WithLabelValues(provider, scope).Observe(seconds)
}
