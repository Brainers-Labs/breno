package integration

import (
	"context"
	"testing"
	"time"

	"company-brain/api/internal/metering"
)

// TestMetering_RecordAndReport is the H5.4 acceptance test: recorded usage
// events aggregate correctly per org and metric, and are org-isolated.
func TestMetering_RecordAndReport(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	svc := metering.NewService(pool)

	orgA := seedOrg(t, pool, "metering org A").String()
	orgB := seedOrg(t, pool, "metering org B").String()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DELETE FROM usage_events WHERE org_id = ANY($1)", []string{orgA, orgB})
	})

	// org A: 3 rag queries, 1500 tokens; org B: 1 query.
	svc.Record(ctx, orgA, metering.MetricRAGQuery, 1)
	svc.Record(ctx, orgA, metering.MetricRAGQuery, 2)
	svc.Record(ctx, orgA, metering.MetricLLMTokens, 1500)
	svc.Record(ctx, orgB, metering.MetricRAGQuery, 1)
	// zero/negative quantities are ignored.
	svc.Record(ctx, orgA, metering.MetricRAGQuery, 0)

	got, err := svc.Report(ctx, orgA, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatalf("report: %v", err)
	}
	totals := map[string]int64{}
	for _, r := range got {
		totals[r.Metric] = r.Total
	}
	if totals[metering.MetricRAGQuery] != 3 {
		t.Errorf("org A rag_query total = %d, want 3", totals[metering.MetricRAGQuery])
	}
	if totals[metering.MetricLLMTokens] != 1500 {
		t.Errorf("org A llm_tokens total = %d, want 1500", totals[metering.MetricLLMTokens])
	}

	// org B must not see org A's usage.
	bReport, _ := svc.Report(ctx, orgB, time.Now().Add(-time.Hour))
	for _, r := range bReport {
		if r.Metric == metering.MetricRAGQuery && r.Total != 1 {
			t.Errorf("org B rag_query total = %d, want 1 (cross-tenant leak?)", r.Total)
		}
		if r.Metric == metering.MetricLLMTokens {
			t.Error("org B should have no token usage")
		}
	}
}
