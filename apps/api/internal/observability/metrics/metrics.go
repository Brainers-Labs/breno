// Package metrics exposes Prometheus instrumentation for the API monolith.
// The /metrics endpoint is intended for scraping inside the private network;
// do not expose it through the public ingress.
package metrics

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	httpRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "company_brain",
		Subsystem: "http",
		Name:      "requests_total",
		Help:      "HTTP requests by route pattern, method, and status code.",
	}, []string{"route", "method", "status"})

	httpRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "company_brain",
		Subsystem: "http",
		Name:      "request_duration_seconds",
		Help:      "HTTP request latency by route pattern and method.",
		Buckets:   []float64{0.005, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
	}, []string{"route", "method"})

	ragStageDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "company_brain",
		Subsystem: "rag",
		Name:      "stage_duration_seconds",
		Help:      "Latency of each RAG pipeline stage (analyze, retrieve, rank, context, generate).",
		Buckets:   []float64{0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30},
	}, []string{"stage"})

	ragQueriesTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "company_brain",
		Subsystem: "rag",
		Name:      "queries_total",
		Help:      "RAG queries by outcome (answered, insufficient, error).",
	}, []string{"outcome"})

	eventQueueDepth = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: "company_brain",
		Subsystem: "events",
		Name:      "queue_depth",
		Help:      "Buffered events per in-process bus channel.",
	}, []string{"channel"})

	webhooksTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "company_brain",
		Subsystem: "connector",
		Name:      "webhooks_total",
		Help:      "Incoming webhooks by provider and result (accepted, rejected, duplicate).",
	}, []string{"provider", "result"})

	auditWriteFailures = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "company_brain",
		Subsystem: "audit",
		Name:      "write_failures_total",
		Help:      "Audit/trust/provenance record writes that failed. Any non-zero value is a compliance signal and should alert.",
	}, []string{"record"})
)

// CountAuditWriteFailure records a dropped audit, trust, or provenance
// write so a silent failure becomes an observable, alertable event.
func CountAuditWriteFailure(record string) {
	auditWriteFailures.WithLabelValues(record).Inc()
}

var (
	agentQueueDepth = promauto.NewGauge(prometheus.GaugeOpts{
		Namespace: "company_brain",
		Subsystem: "agent",
		Name:      "task_queue_depth",
		Help:      "Tasks waiting in the orchestrator's bounded work queue.",
	})

	agentTasksRejected = promauto.NewCounter(prometheus.CounterOpts{
		Namespace: "company_brain",
		Subsystem: "agent",
		Name:      "tasks_rejected_total",
		Help:      "Tasks rejected because the work queue was full (backpressure).",
	})

	agentTasksRetried = promauto.NewCounter(prometheus.CounterOpts{
		Namespace: "company_brain",
		Subsystem: "agent",
		Name:      "tasks_retried_total",
		Help:      "Agent task attempts retried after a transient failure.",
	})
)

// SetAgentQueueDepth reports the orchestrator work-queue depth.
func SetAgentQueueDepth(n int) { agentQueueDepth.Set(float64(n)) }

// CountAgentTaskRejected records a task shed under backpressure.
func CountAgentTaskRejected() { agentTasksRejected.Inc() }

// CountAgentTaskRetried records a transient-failure retry of an agent task.
func CountAgentTaskRetried() { agentTasksRetried.Inc() }

// AuditWriteFailuresForTest exposes the counter for a given record label to
// tests via prometheus/testutil. Not for production use.
func AuditWriteFailuresForTest(record string) prometheus.Counter {
	return auditWriteFailures.WithLabelValues(record)
}

// Handler serves the Prometheus scrape endpoint.
func Handler() http.Handler {
	return promhttp.Handler()
}

// HTTPMiddleware records request counts and latencies keyed by the chi route
// pattern (e.g. /api/v1/documents/{id}) so IDs do not explode cardinality.
func HTTPMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)

		route := "unmatched"
		if rctx := chi.RouteContext(r.Context()); rctx != nil {
			if p := rctx.RoutePattern(); p != "" {
				route = p
			}
		}
		httpRequestsTotal.WithLabelValues(route, r.Method, strconv.Itoa(sw.status)).Inc()
		httpRequestDuration.WithLabelValues(route, r.Method).Observe(time.Since(start).Seconds())
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// Flush forwards http.Flusher through the wrapper. Without this, every SSE
// endpoint (/events/stream, /search/ask/stream) failed its Flusher assertion
// in a live deployment: this middleware wraps ALL routes, and an embedded
// ResponseWriter does not satisfy interface type assertions on the wrapper.
func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// ObserveRAGStage records the latency of one RAG pipeline stage.
func ObserveRAGStage(stage string, d time.Duration) {
	ragStageDuration.WithLabelValues(stage).Observe(d.Seconds())
}

// CountRAGQuery records a completed RAG query by outcome.
func CountRAGQuery(outcome string) {
	ragQueriesTotal.WithLabelValues(outcome).Inc()
}

// SetEventQueueDepth reports the buffered event count for a bus channel.
func SetEventQueueDepth(channel string, depth int) {
	eventQueueDepth.WithLabelValues(channel).Set(float64(depth))
}

// CountWebhook records an incoming webhook result for a provider.
func CountWebhook(provider, result string) {
	webhooksTotal.WithLabelValues(provider, result).Inc()
}
