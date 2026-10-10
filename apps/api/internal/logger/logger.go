package logger

import (
	"context"
	"log/slog"
	"os"
	"sync"

	"company-brain/api/internal/observability/sentryhook"
	"go.opentelemetry.io/otel/trace"
)

var (
	once sync.Once
	log  *slog.Logger
)

// InitLogger sets up a standardized structured logger using slog. Every
// Error-level record is also forwarded to Sentry (sentryhook.ErrorHandler) —
// a no-op wrapper when SENTRY_DSN is unset, so this is safe unconditionally.
func InitLogger(levelStr, formatStr string) {
	once.Do(func() {
		var level slog.Level
		switch levelStr {
		case "debug":
			level = slog.LevelDebug
		case "info":
			level = slog.LevelInfo
		case "warn":
			level = slog.LevelWarn
		case "error":
			level = slog.LevelError
		default:
			level = slog.LevelInfo
		}

		var handler slog.Handler
		if formatStr == "text" {
			// Human-readable format for local development
			handler = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
				Level: level,
			})
		} else {
			// Standard production JSON format
			handler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
				Level: level,
			})
		}

		// TraceHandler sits next to the base handler so both the text and the
		// JSON formats gain trace ids; Sentry stays outermost and keeps
		// forwarding Error records exactly as before.
		log = slog.New(sentryhook.NewErrorHandler(NewTraceHandler(handler)))
		slog.SetDefault(log)
	})
}

// Log returns the default structured logger instance
func Log() *slog.Logger {
	if log == nil {
		InitLogger("info", "json")
	}
	return log
}

// Context keys definition
type contextKey string

const RequestIDKey contextKey = "request_id"

// WithRequestID attaches standard RequestID attributes to logs context
func WithRequestID(ctx context.Context, logger *slog.Logger) *slog.Logger {
	if reqID, ok := ctx.Value(RequestIDKey).(string); ok {
		return logger.With("request_id", reqID)
	}
	return logger
}

// traceHandler decorates an slog.Handler so that every record carries the
// trace id of the OpenTelemetry span active in the record's context. Without
// it an operator reading the logs cannot join a line to the trace (Tempo) the
// request, the ask stage or the ingestion/sync job produced.
type traceHandler struct {
	inner slog.Handler
}

// NewTraceHandler wraps h so records logged through a context that carries a
// live span gain a `trace_id` attribute. It is transparent everywhere else:
// when the context holds no span — or an invalid/zero span context, which is
// what the global no-op provider yields when tracing is unconfigured — the
// output is byte-for-byte what h would have written. WithAttrs and WithGroup
// are forwarded, preserving the logger's accumulated attributes.
//
// A span reaches a handler only through a context-aware call
// (InfoContext / WarnContext / ErrorContext / DebugContext). The plain
// Info/Warn/… variants pass context.Background(), so they never carry a trace
// id — threading a ctx into the log call is half of using this.
func NewTraceHandler(h slog.Handler) slog.Handler {
	return &traceHandler{inner: h}
}

func (h *traceHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *traceHandler) Handle(ctx context.Context, record slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		record.AddAttrs(slog.String("trace_id", sc.TraceID().String()))
	}
	return h.inner.Handle(ctx, record)
}

func (h *traceHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &traceHandler{inner: h.inner.WithAttrs(attrs)}
}

func (h *traceHandler) WithGroup(name string) slog.Handler {
	return &traceHandler{inner: h.inner.WithGroup(name)}
}
