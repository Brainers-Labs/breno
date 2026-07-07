package telemetry

import (
	"sync/atomic"
)

type PolicyMetrics struct {
	EvaluationsCount int64
	ViolationsCount  int64
	RedactionsCount  int64
}

func (pm *PolicyMetrics) RecordEvaluation() {
	atomic.AddInt64(&pm.EvaluationsCount, 1)
}

func (pm *PolicyMetrics) RecordViolation() {
	atomic.AddInt64(&pm.ViolationsCount, 1)
}

func (pm *PolicyMetrics) RecordRedaction() {
	atomic.AddInt64(&pm.RedactionsCount, 1)
}
