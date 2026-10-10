// Package dbtrace instruments pgx with OpenTelemetry client spans so every
// database call joins the trace of the request (or background job) that
// caused it. The pool installs one Tracer (see postgres.NewClient) and pgx
// hands it every query, batch and copy it runs.
//
// It is written directly against the pgx QueryTracer/BatchTracer interfaces:
// the go.opentelemetry.io/otel contrib otelpgx package is not part of this
// repository's dependency set, and adding a dependency is not possible from
// this offline, read-only module cache. The effect is the same — one child
// client span per statement, parented on the caller's span.
//
// When tracing is unconfigured otel's global provider records nothing, so the
// tracer costs a no-op and needs no collector: local development and CI are
// unaffected.
//
// Privacy: a span records only the *shape* of a statement — the leading SQL
// verb and a copy of the SQL with string literals redacted. Parameter values
// (pgx Args) are never read, so no document content, credential or personal
// data can reach a span attribute.
package dbtrace

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

const tracerName = "brainers/db"

// Tracer implements pgx.QueryTracer and pgx.BatchTracer.
type Tracer struct{}

// NewTracer returns the pgx tracer to assign to a pool's ConnConfig.Tracer.
func NewTracer() *Tracer { return &Tracer{} }

var (
	_ pgx.QueryTracer = (*Tracer)(nil)
	_ pgx.BatchTracer = (*Tracer)(nil)
)

// spanKey carries the span a Start call produced across to the matching End
// call. pgx threads the context returned by TraceQueryStart into
// TraceQueryEnd, so the span is always the right one — never an outer span the
// caller already had in the context (which a bare SpanFromContext would
// wrongly end).
type spanKey struct{}

// TraceQueryStart begins a client span for one Query/QueryRow/Exec.
func (t *Tracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if skip(data.SQL) {
		return ctx
	}
	op := operation(data.SQL)
	ctx, span := otel.Tracer(tracerName).Start(ctx, "db."+op,
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", op),
			attribute.String("db.statement", sanitizeSQL(data.SQL)),
		),
	)
	return context.WithValue(ctx, spanKey{}, span)
}

// TraceQueryEnd ends the span begun in TraceQueryStart.
func (t *Tracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	span, ok := ctx.Value(spanKey{}).(trace.Span)
	if !ok {
		return
	}
	if data.Err != nil {
		span.RecordError(data.Err)
	}
	span.End()
}

// TraceBatchStart begins one span for a whole SendBatch. Individual statements
// in the batch are not spanned: a batch is the unit the caller issued.
func (t *Tracer) TraceBatchStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchStartData) context.Context {
	ctx, span := otel.Tracer(tracerName).Start(ctx, "db.batch",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(attribute.String("db.system", "postgresql")),
	)
	return context.WithValue(ctx, spanKey{}, span)
}

// TraceBatchQuery is a no-op; the batch span already covers the work.
func (t *Tracer) TraceBatchQuery(context.Context, *pgx.Conn, pgx.TraceBatchQueryData) {}

// TraceBatchEnd ends the batch span.
func (t *Tracer) TraceBatchEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceBatchEndData) {
	span, ok := ctx.Value(spanKey{}).(trace.Span)
	if !ok {
		return
	}
	if data.Err != nil {
		span.RecordError(data.Err)
	}
	span.End()
}

// skip drops the statements that would only add noise: the empty statement and
// the row-level-security GUC set/clear the pool runs on every acquire/release
// (those are pool plumbing, not the request's own work).
func skip(sql string) bool {
	trimmed := strings.TrimSpace(sql)
	if trimmed == "" {
		return true
	}
	return strings.Contains(trimmed, "app.current_org")
}

// operation returns the leading SQL verb, uppercased (SELECT, INSERT, WITH, …).
// It reads the comment-stripped summary, so a statement that opens with a
// comment or a wrapping parenthesis still reports its real verb.
func operation(sql string) string {
	s := strings.TrimLeft(sanitizeSQL(sql), " \t\r\n(")
	end := 0
	for end < len(s) {
		c := s[end]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			end++
			continue
		}
		break
	}
	if end == 0 {
		return "QUERY"
	}
	return strings.ToUpper(s[:end])
}

// sanitizeSQL produces a bounded, literal-redacted summary of a statement for
// the db.statement attribute: comments and quoted string literals are removed
// (a literal is exactly where a value would appear), whitespace is collapsed,
// and the result is truncated. Parameter placeholders ($1, $2) are kept — they
// are shape, not value.
func sanitizeSQL(sql string) string {
	const maxLen = 500
	var b strings.Builder
	b.Grow(len(sql))

	rs := []rune(sql)
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		// Line comment.
		if c == '-' && i+1 < len(rs) && rs[i+1] == '-' {
			for i < len(rs) && rs[i] != '\n' {
				i++
			}
			b.WriteRune(' ')
			continue
		}
		// Block comment.
		if c == '/' && i+1 < len(rs) && rs[i+1] == '*' {
			i += 2
			for i+1 < len(rs) && !(rs[i] == '*' && rs[i+1] == '/') {
				i++
			}
			i++ // skip the closing '/'
			b.WriteRune(' ')
			continue
		}
		// Single-quoted string literal (with '' escapes).
		if c == '\'' {
			i++
			for i < len(rs) {
				if rs[i] == '\'' {
					if i+1 < len(rs) && rs[i+1] == '\'' {
						i += 2
						continue
					}
					break
				}
				i++
			}
			b.WriteRune('?')
			continue
		}
		b.WriteRune(c)
	}

	out := strings.Join(strings.Fields(b.String()), " ")
	if len(out) > maxLen {
		return out[:maxLen] + "..."
	}
	return out
}
