package search

import (
	"errors"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"company-brain/api/internal/observability/metrics"
)

// auditWrite must convert a failed compliance write into an observable
// metric increment, never a silent drop (audit SEC-8 / H1.5).
func TestAuditWrite_FailureIncrementsMetric(t *testing.T) {
	before := testutil.ToFloat64(metrics.AuditWriteFailuresForTest("search_history"))

	auditWrite("search_history", "hist-123", errors.New("db down"))

	after := testutil.ToFloat64(metrics.AuditWriteFailuresForTest("search_history"))
	if after != before+1 {
		t.Fatalf("expected audit-failure counter to increment by 1, got %v -> %v", before, after)
	}
}

func TestAuditWrite_SuccessDoesNotIncrement(t *testing.T) {
	before := testutil.ToFloat64(metrics.AuditWriteFailuresForTest("trust_score"))

	auditWrite("trust_score", "hist-456", nil)

	after := testutil.ToFloat64(metrics.AuditWriteFailuresForTest("trust_score"))
	if after != before {
		t.Fatalf("nil error must not increment the failure counter, got %v -> %v", before, after)
	}
}
