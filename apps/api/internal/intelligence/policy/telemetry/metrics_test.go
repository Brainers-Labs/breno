package telemetry

import (
	"sync"
	"testing"
)

func TestPolicyMetrics_RecordsIncrementIndependently(t *testing.T) {
	pm := &PolicyMetrics{}
	pm.RecordEvaluation()
	pm.RecordEvaluation()
	pm.RecordViolation()
	pm.RecordRedaction()
	pm.RecordRedaction()
	pm.RecordRedaction()

	if pm.EvaluationsCount != 2 {
		t.Errorf("EvaluationsCount = %d, want 2", pm.EvaluationsCount)
	}
	if pm.ViolationsCount != 1 {
		t.Errorf("ViolationsCount = %d, want 1", pm.ViolationsCount)
	}
	if pm.RedactionsCount != 3 {
		t.Errorf("RedactionsCount = %d, want 3", pm.RedactionsCount)
	}
}

// These counters are read from a dashboard while being written by concurrent
// request-handling goroutines — worth confirming the atomic ops actually
// hold under real concurrent writers, not just trusting the atomic.AddInt64
// call is present.
func TestPolicyMetrics_ConcurrentIncrementsHaveNoLostUpdates(t *testing.T) {
	pm := &PolicyMetrics{}
	const goroutines = 100
	const perGoroutine = 100

	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			for j := 0; j < perGoroutine; j++ {
				pm.RecordEvaluation()
			}
		}()
	}
	wg.Wait()

	want := int64(goroutines * perGoroutine)
	if pm.EvaluationsCount != want {
		t.Errorf("EvaluationsCount = %d, want %d (lost updates under concurrency)", pm.EvaluationsCount, want)
	}
}
