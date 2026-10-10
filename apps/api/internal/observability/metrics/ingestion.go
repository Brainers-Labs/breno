package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Ingestion pipeline metrics (10E): how much captured knowledge is still
// waiting to be indexed, and how the runs that do happen end. The backlog is
// the leading indicator an SLO on ingestion freshness is built on.
var (
	ingestionBacklog = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: "company_brain",
		Subsystem: "ingestion",
		Name:      "backlog",
		Help:      "Processing jobs by state (queued, processing): captured knowledge still waiting to be extracted, embedded and indexed.",
	}, []string{"state"})

	ingestionJobsFinished = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "company_brain",
		Subsystem: "ingestion",
		Name:      "jobs_finished_total",
		Help:      "Ingestion pipeline runs that reached an outcome, by outcome (completed, retried, failed).",
	}, []string{"outcome"})
)

// SetIngestionBacklog reports the number of processing jobs in one state.
func SetIngestionBacklog(state string, n int) {
	ingestionBacklog.WithLabelValues(state).Set(float64(n))
}

// CountIngestionJob records one pipeline run's outcome.
func CountIngestionJob(outcome string) { ingestionJobsFinished.WithLabelValues(outcome).Inc() }
