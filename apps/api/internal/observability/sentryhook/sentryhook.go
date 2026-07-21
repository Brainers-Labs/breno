// Package sentryhook wires Go backend errors into Sentry, mirroring the
// frontend's existing env-gated setup (apps/web/instrumentation*.ts): unset
// SENTRY_DSN and the SDK is inert — Init still succeeds, every Capture* call
// silently no-ops (sentry-go's own documented behavior for an empty DSN).
package sentryhook

import (
	"context"
	"log/slog"
	"time"

	"github.com/getsentry/sentry-go"
)

// Init configures the global Sentry hub. Safe to call unconditionally: with
// dsn == "" the SDK reports itself disabled and every subsequent Capture*
// call becomes a no-op, so callers never need their own enabled/disabled
// branch.
func Init(dsn, environment, release string) (flush func(), err error) {
	if err := sentry.Init(sentry.ClientOptions{
		Dsn:              dsn,
		Environment:      environment,
		Release:          release,
		AttachStacktrace: true,
	}); err != nil {
		return func() {}, err
	}
	return func() { sentry.Flush(2 * time.Second) }, nil
}

// RecoverAndReport reports a recovered panic to Sentry. Called from the
// Recovery middleware alongside its existing slog logging — this is purely
// additive, never replaces the panic response the middleware already sends.
func RecoverAndReport(recovered any) {
	sentry.CurrentHub().Recover(recovered)
}

// ErrorHandler wraps an existing slog.Handler, forwarding every Error-level
// record to Sentry as a message capture (with attached slog attributes as
// extra context) in addition to letting it flow through to the wrapped
// handler exactly as before. Warn/Info/Debug records pass through untouched.
type ErrorHandler struct {
	slog.Handler
}

func NewErrorHandler(h slog.Handler) *ErrorHandler {
	return &ErrorHandler{Handler: h}
}

func (h *ErrorHandler) Handle(ctx context.Context, record slog.Record) error {
	if record.Level >= slog.LevelError {
		event := sentry.NewEvent()
		event.Level = sentry.LevelError
		event.Message = record.Message
		attrs := make(sentry.Context, record.NumAttrs())
		record.Attrs(func(a slog.Attr) bool {
			attrs[a.Key] = a.Value.Any()
			return true
		})
		event.Contexts["log_attrs"] = attrs
		sentry.CaptureEvent(event)
	}
	return h.Handler.Handle(ctx, record)
}
