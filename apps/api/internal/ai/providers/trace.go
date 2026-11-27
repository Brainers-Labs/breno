package providers

import (
	"context"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// llmTracerName is the instrumentation scope for every model call this
// package (and the provider implementations under it) makes.
const llmTracerName = "brainers/llm"

// Span attribute keys, following the OpenTelemetry GenAI semantic
// conventions. Deliberately absent: prompt, completion or any message content
// — a span must never carry what the model was asked, or what it answered.
const (
	attrGenAISystem        = "gen_ai.system" // #nosec G101 -- OTel attribute name
	attrGenAIRequestModel  = "gen_ai.request.model"
	attrGenAIResponseModel = "gen_ai.response.model"      // #nosec G101 -- OTel attribute name
	attrGenAIInputTokens   = "gen_ai.usage.input_tokens"  // #nosec G101 -- OTel attribute name
	attrGenAIOutputTokens  = "gen_ai.usage.output_tokens" // #nosec G101 -- OTel attribute name
	attrGenAITotalTokens   = "gen_ai.usage.total_tokens" // #nosec G101 -- OTel attribute name
	attrGenAIFinishReason  = "gen_ai.response.finish_reason"
)

// StartGenerate opens a client span for one model call, named "llm.generate".
// When tracing is unconfigured the span is a no-op, so providers call this
// unconditionally. Callers must finish the span with EndGenerate.
func StartGenerate(ctx context.Context, system, model string) (context.Context, trace.Span) {
	attrs := make([]attribute.KeyValue, 0, 2)
	if system != "" {
		attrs = append(attrs, attribute.String(attrGenAISystem, system))
	}
	if model != "" {
		attrs = append(attrs, attribute.String(attrGenAIRequestModel, model))
	}
	return otel.Tracer(llmTracerName).Start(ctx, "llm.generate",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(attrs...),
	)
}

// EndGenerate records the token usage and outcome of a model call and ends
// the span. resp is ignored when err is non-nil.
func EndGenerate(span trace.Span, resp GenerateResponse, err error) {
	if err != nil {
		recordError(span, err)
		span.End()
		return
	}
	recordUsage(span, resp)
	span.End()
}

// recordUsage copies the token counts and model the provider reported onto the
// span. Only ever called with the response envelope — never with its Content.
func recordUsage(span trace.Span, resp GenerateResponse) {
	span.SetAttributes(
		attribute.Int(attrGenAIInputTokens, resp.PromptTokens),
		attribute.Int(attrGenAIOutputTokens, resp.OutputTokens),
		attribute.Int(attrGenAITotalTokens, resp.TotalTokens),
	)
	if resp.ModelUsed != "" {
		span.SetAttributes(attribute.String(attrGenAIResponseModel, resp.ModelUsed))
	}
	if resp.FinishReason != "" {
		span.SetAttributes(attribute.String(attrGenAIFinishReason, resp.FinishReason))
	}
}

func recordError(span trace.Span, err error) {
	if err == nil {
		return
	}
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
}

// providerSystem / providerModel split a provider's Name() into a system
// identifier and a model identifier for the stream span. "qwen-plus" has no
// separator (system="qwen-plus", model=""); "anthropic:claude-sonnet-5"
// splits on the colon.
func providerSystem(name string) string {
	if i := strings.IndexAny(name, ":["); i >= 0 {
		return name[:i]
	}
	return name
}

func providerModel(name string) string {
	if i := strings.Index(name, ":"); i >= 0 {
		return name[i+1:]
	}
	return ""
}
