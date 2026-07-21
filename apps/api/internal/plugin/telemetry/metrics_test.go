package telemetry

import (
	"testing"
	"time"
)

func TestMetricTracker_RecordCall_FirstCallInitializesMetrics(t *testing.T) {
	mt := NewMetricTracker()
	mt.RecordCall("my-plugin", 100*time.Millisecond, true)

	m := mt.metrics["my-plugin"]
	if m == nil {
		t.Fatal("expected a metrics entry to be created for a new plugin name")
	}
	if m.InvocationCount != 1 || m.SuccessCount != 1 || m.FailureCount != 0 {
		t.Errorf("got invocations=%d success=%d failure=%d, want 1/1/0", m.InvocationCount, m.SuccessCount, m.FailureCount)
	}
	if m.AverageLatency != 100*time.Millisecond {
		t.Errorf("AverageLatency = %v, want 100ms after a single call", m.AverageLatency)
	}
}

func TestMetricTracker_RecordCall_TracksFailuresSeparately(t *testing.T) {
	mt := NewMetricTracker()
	mt.RecordCall("my-plugin", time.Millisecond, true)
	mt.RecordCall("my-plugin", time.Millisecond, false)
	mt.RecordCall("my-plugin", time.Millisecond, false)

	m := mt.metrics["my-plugin"]
	if m.InvocationCount != 3 || m.SuccessCount != 1 || m.FailureCount != 2 {
		t.Errorf("got invocations=%d success=%d failure=%d, want 3/1/2", m.InvocationCount, m.SuccessCount, m.FailureCount)
	}
}

func TestMetricTracker_RecordCall_AveragesLatencyAcrossCalls(t *testing.T) {
	mt := NewMetricTracker()
	mt.RecordCall("my-plugin", 100*time.Millisecond, true)
	mt.RecordCall("my-plugin", 200*time.Millisecond, true)

	m := mt.metrics["my-plugin"]
	want := 150 * time.Millisecond
	if m.AverageLatency != want {
		t.Errorf("AverageLatency = %v, want %v", m.AverageLatency, want)
	}
}

func TestMetricTracker_RecordCall_TracksMultiplePluginsSeparately(t *testing.T) {
	mt := NewMetricTracker()
	mt.RecordCall("plugin-a", time.Millisecond, true)
	mt.RecordCall("plugin-b", time.Millisecond, true)
	mt.RecordCall("plugin-b", time.Millisecond, true)

	if mt.metrics["plugin-a"].InvocationCount != 1 {
		t.Errorf("plugin-a invocations = %d, want 1", mt.metrics["plugin-a"].InvocationCount)
	}
	if mt.metrics["plugin-b"].InvocationCount != 2 {
		t.Errorf("plugin-b invocations = %d, want 2", mt.metrics["plugin-b"].InvocationCount)
	}
}
