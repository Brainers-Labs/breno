package trust

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"company-brain/api/internal/domain/trust"
)

type TelemetryCollector struct {
	engine *TrustEngine
	log    *slog.Logger
	mu     sync.Mutex
	traces map[string]*trust.AIMetrics
}

func NewTelemetryCollector(engine *TrustEngine, log *slog.Logger) *TelemetryCollector {
	if log == nil {
		log = slog.Default()
	}
	return &TelemetryCollector{
		engine: engine,
		log:    log,
		traces: make(map[string]*trust.AIMetrics),
	}
}

func (c *TelemetryCollector) StartTrace(ctx context.Context, historyID string, model string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.traces[historyID] = &trust.AIMetrics{
		HistoryID: historyID,
		Model:     model,
		CreatedAt: time.Now(),
	}
}

func (c *TelemetryCollector) RecordLatency(historyID string, metricType string, start time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()

	trace, exists := c.traces[historyID]
	if !exists {
		return
	}

	duration := int(time.Since(start).Milliseconds())
	switch metricType {
	case "retrieval":
		trace.RetrievalLatencyMS = duration
	case "graph":
		trace.GraphLatencyMS = duration
	case "reasoning":
		trace.ReasoningLatencyMS = duration
	case "workflow":
		trace.WorkflowDurationMS = duration
	case "connector":
		trace.ConnectorLatencyMS = duration
	case "memory":
		trace.MemoryRetrievalTimeMS = duration
	case "overall":
		trace.LatencyMS = duration
	}
}

func (c *TelemetryCollector) RecordTokens(historyID string, prompt, completion int) {
	c.mu.Lock()
	defer c.mu.Unlock()

	trace, exists := c.traces[historyID]
	if !exists {
		return
	}
	trace.PromptTokens = prompt
	trace.CompletionTokens = completion
}

func (c *TelemetryCollector) RecordCounts(historyID string, retries, fallbacks int, cacheHit float64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	trace, exists := c.traces[historyID]
	if !exists {
		return
	}
	trace.RetryCount = retries
	trace.FallbackCount = fallbacks
	trace.CacheHitRatio = cacheHit
}

func (c *TelemetryCollector) CommitTrace(ctx context.Context, historyID string, hallucinationRate float64) {
	c.mu.Lock()
	trace, exists := c.traces[historyID]
	if exists {
		delete(c.traces, historyID)
	}
	c.mu.Unlock()

	if !exists {
		return
	}

	trace.HallucinationRate = hallucinationRate
	if trace.LatencyMS == 0 {
		trace.LatencyMS = int(time.Since(trace.CreatedAt).Milliseconds())
	}

	err := c.engine.SaveAIMetrics(ctx, trace)
	if err != nil {
		c.log.Error("Failed to save telemetry trace", slog.String("history_id", historyID), slog.Any("error", err))
	}
}
