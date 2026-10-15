package platformadmin

import (
	"context"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// The API already counts every request and times it (Prometheus, internal/
// observability/metrics). The portal reads those same counters in process once a
// minute and keeps the last day of differences, so the Overview can draw traffic,
// errors and latency without a Prometheus server. It is honest about what it is:
// one process, since it last started. For history across restarts and several
// replicas, point Grafana at /metrics (infra/monitoring).

// SeriesPoint is one minute of traffic.
type SeriesPoint struct {
	T        time.Time `json:"t"`
	Requests float64   `json:"requests"`
	Errors   float64   `json:"errors"` // 5xx
	P95ms    float64   `json:"p95_ms"`
}

// HTTPStats is the lifetime of this process.
type HTTPStats struct {
	Since     time.Time `json:"since"`
	Requests  float64   `json:"requests"`
	Errors    float64   `json:"errors_5xx"`
	ErrorRate float64   `json:"error_rate"`
	P50ms     float64   `json:"p50_ms"`
	P95ms     float64   `json:"p95_ms"`
}

type bucket struct {
	le    float64
	count float64
}

type snapshot struct {
	requests, errors float64
	buckets          []bucket // cumulative, summed across routes
	rag              map[string]float64
}

const keepPoints = 24 * 60

// Sampler keeps the last day of per-minute traffic.
type Sampler struct {
	mu      sync.Mutex
	started time.Time
	last    *snapshot
	points  []SeriesPoint
	cur     snapshot
}

func NewSampler() *Sampler { return &Sampler{started: time.Now()} }

// Run samples every minute until ctx ends.
func (s *Sampler) Run(ctx context.Context) {
	s.sample(time.Now())
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			s.sample(now)
		}
	}
}

func skipRoute(route string) bool {
	return strings.Contains(route, "/health") || strings.HasSuffix(route, "/metrics") || strings.HasPrefix(route, "/api/v1/platform-admin")
}

func takeSnapshot() snapshot {
	snap := snapshot{rag: map[string]float64{}}
	mfs, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		return snap
	}
	merged := map[float64]float64{}
	for _, mf := range mfs {
		switch mf.GetName() {
		case "company_brain_http_requests_total":
			for _, m := range mf.GetMetric() {
				var route, status string
				for _, l := range m.GetLabel() {
					switch l.GetName() {
					case "route":
						route = l.GetValue()
					case "status":
						status = l.GetValue()
					}
				}
				if skipRoute(route) {
					continue
				}
				v := m.GetCounter().GetValue()
				snap.requests += v
				if strings.HasPrefix(status, "5") {
					snap.errors += v
				}
			}
		case "company_brain_http_request_duration_seconds":
			for _, m := range mf.GetMetric() {
				route := ""
				for _, l := range m.GetLabel() {
					if l.GetName() == "route" {
						route = l.GetValue()
					}
				}
				if skipRoute(route) {
					continue
				}
				for _, b := range m.GetHistogram().GetBucket() {
					merged[b.GetUpperBound()] += float64(b.GetCumulativeCount())
				}
			}
		case "company_brain_rag_queries_total":
			for _, m := range mf.GetMetric() {
				for _, l := range m.GetLabel() {
					if l.GetName() == "outcome" {
						snap.rag[l.GetValue()] += m.GetCounter().GetValue()
					}
				}
			}
		}
	}
	for le, c := range merged {
		snap.buckets = append(snap.buckets, bucket{le, c})
	}
	sort.Slice(snap.buckets, func(i, j int) bool { return snap.buckets[i].le < snap.buckets[j].le })
	return snap
}

// quantile estimates a quantile (seconds) from cumulative histogram buckets.
func quantile(q float64, b []bucket) float64 {
	if len(b) == 0 {
		return 0
	}
	total := b[len(b)-1].count
	if total <= 0 {
		return 0
	}
	rank := q * total
	prevLE, prevC := 0.0, 0.0
	for _, x := range b {
		if x.count >= rank {
			if math.IsInf(x.le, 1) {
				return prevLE
			}
			if x.count == prevC {
				return x.le
			}
			return prevLE + (x.le-prevLE)*(rank-prevC)/(x.count-prevC)
		}
		prevLE, prevC = x.le, x.count
	}
	return prevLE
}

func (s *Sampler) sample(now time.Time) {
	cur := takeSnapshot()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cur = cur
	if s.last != nil {
		delta := make([]bucket, len(cur.buckets))
		for i, b := range cur.buckets {
			prev := 0.0
			if i < len(s.last.buckets) {
				prev = s.last.buckets[i].count
			}
			delta[i] = bucket{b.le, math.Max(0, b.count-prev)}
		}
		p := SeriesPoint{T: now, Requests: math.Max(0, cur.requests-s.last.requests), Errors: math.Max(0, cur.errors-s.last.errors), P95ms: quantile(0.95, delta) * 1000}
		s.points = append(s.points, p)
		if len(s.points) > keepPoints {
			s.points = s.points[len(s.points)-keepPoints:]
		}
	}
	s.last = &cur
}

// Series returns a copy of the per-minute points.
func (s *Sampler) Series() []SeriesPoint {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]SeriesPoint(nil), s.points...)
}

// Stats summarises this process's lifetime.
func (s *Sampler) Stats() HTTPStats {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := HTTPStats{Since: s.started, Requests: s.cur.requests, Errors: s.cur.errors,
		P50ms: quantile(0.5, s.cur.buckets) * 1000, P95ms: quantile(0.95, s.cur.buckets) * 1000}
	if st.Requests > 0 {
		st.ErrorRate = st.Errors / st.Requests
	}
	return st
}

// RAG returns answer outcomes (answered, insufficient, error) since start.
func (s *Sampler) RAG() map[string]float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]float64{}
	for k, v := range s.cur.rag {
		out[k] = v
	}
	return out
}
