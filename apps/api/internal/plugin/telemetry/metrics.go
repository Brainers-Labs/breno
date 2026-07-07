package telemetry

import (
	"time"
)

type PluginMetrics struct {
	InvocationCount int64
	SuccessCount    int64
	FailureCount    int64
	AverageLatency  time.Duration
	MemoryBytesUsed int64
	CPUPercentage   float64
}

type MetricTracker struct {
	metrics map[string]*PluginMetrics
}

func NewMetricTracker() *MetricTracker {
	return &MetricTracker{
		metrics: make(map[string]*PluginMetrics),
	}
}

func (t *MetricTracker) RecordCall(pluginName string, duration time.Duration, isSuccess bool) {
	m, exists := t.metrics[pluginName]
	if !exists {
		m = &PluginMetrics{}
		t.metrics[pluginName] = m
	}

	m.InvocationCount++
	if isSuccess {
		m.SuccessCount++
	} else {
		m.FailureCount++
	}
	// Simple running average calculation
	m.AverageLatency = (m.AverageLatency*time.Duration(m.InvocationCount-1) + duration) / time.Duration(m.InvocationCount)
}
