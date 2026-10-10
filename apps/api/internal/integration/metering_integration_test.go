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

	orgA := seedOrg(t, pool, "metering org A")
	orgB := seedOrg(t, pool, "metering org B")
	t.Cleanup(func() {
		_, _ = pool.Exec(orgScope(orgA), "DELETE FROM usage_events WHERE org_id = $1", orgA.String())
		_, _ = pool.Exec(orgScope(orgB), "DELETE FROM usage_events WHERE org_id = $1", orgB.String())
	})

	// org A: 3 rag queries, 1500 tokens; org B: 1 query.
	svc.Record(ctx, orgA.String(), metering.MetricRAGQuery, 1)
	svc.Record(ctx, orgA.String(), metering.MetricRAGQuery, 2)
	svc.Record(ctx, orgA.String(), metering.MetricLLMTokens, 1500)
	svc.Record(ctx, orgB.String(), metering.MetricRAGQuery, 1)
	// zero/negative quantities are ignored.
	svc.Record(ctx, orgA.String(), metering.MetricRAGQuery, 0)

	got, err := svc.Report(orgScope(orgA), orgA.String(), time.Now().Add(-time.Hour))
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
	bReport, _ := svc.Report(orgScope(orgB), orgB.String(), time.Now().Add(-time.Hour))
	for _, r := range bReport {
		if r.Metric == metering.MetricRAGQuery && r.Total != 1 {
			t.Errorf("org B rag_query total = %d, want 1 (cross-tenant leak?)", r.Total)
		}
		if r.Metric == metering.MetricLLMTokens {
			t.Error("org B should have no token usage")
		}
	}
}
