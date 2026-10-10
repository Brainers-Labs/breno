package dbtrace

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// withRecorder installs an in-memory tracer provider for the duration of a
// test, so the spans dbtrace starts can be inspected.
func withRecorder(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)))
	t.Cleanup(func() { otel.SetTracerProvider(prev) })
	return rec
}

func TestTraceQueryRecordsShapeWithoutValues(t *testing.T) {
	rec := withRecorder(t)
	tr := NewTracer()

	ctx := tr.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{
		SQL:  "SELECT id, title FROM documents WHERE org_id = $1 AND title = 'Blood Pressure 120/80' -- by patient",
		Args: []any{"org-secret-value"},
	})
	tr.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{})

	spans := rec.Ended()
	if len(spans) != 1 {
		t.Fatalf("ended spans = %d, want 1", len(spans))
	}
	sp := spans[0]
	if sp.Name() != "db.SELECT" {
		t.Errorf("span name = %q, want db.SELECT", sp.Name())
	}
	attrs := map[string]any{}
	for _, kv := range sp.Attributes() {
		attrs[string(kv.Key)] = kv.Value.AsInterface()
	}
	if attrs["db.system"] != "postgresql" {
		t.Errorf("db.system = %v", attrs["db.system"])
	}
	if attrs["db.operation"] != "SELECT" {
		t.Errorf("db.operation = %v", attrs["db.operation"])
	}
	stmt, _ := attrs["db.statement"].(string)
	if strings.Contains(stmt, "Blood Pressure") {
		t.Errorf("db.statement leaked a literal: %q", stmt)
	}
	if strings.Contains(stmt, "org-secret-value") {
		t.Errorf("db.statement leaked a parameter value: %q", stmt)
	}
	if !strings.Contains(stmt, "$1") {
		t.Errorf("db.statement dropped the placeholder shape: %q", stmt)
	}
}

func TestTraceQuerySkipsRLSAndEmptyStatements(t *testing.T) {
	rec := withRecorder(t)
	tr := NewTracer()

	for _, sql := range []string{"", "   ", "SET app.current_org = 'abc'", "SELECT set_config('app.current_org', $1, false)"} {
		ctx := tr.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{SQL: sql})
		tr.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{})
	}
	if got := len(rec.Ended()); got != 0 {
		t.Fatalf("ended spans = %d, want 0 (pool plumbing must not be traced)", got)
	}
}

func TestTraceQueryEndDoesNotEndAnOuterSpan(t *testing.T) {
	rec := withRecorder(t)

	outerCtx, outer := otel.Tracer("test").Start(context.Background(), "outer")
	tr := NewTracer()
	// A skipped statement must leave the caller's outer span untouched.
	ctx := tr.TraceQueryStart(outerCtx, nil, pgx.TraceQueryStartData{SQL: "SET app.current_org = 'abc'"})
	tr.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{})
	if got := len(rec.Ended()); got != 0 {
		t.Fatalf("outer span was ended early: ended = %d", got)
	}
	outer.End()
	if got := len(rec.Ended()); got != 1 {
		t.Fatalf("outer span not ended: ended = %d, want 1", got)
	}
}

func TestTraceBatchStartsOneSpan(t *testing.T) {
	rec := withRecorder(t)
	tr := NewTracer()

	ctx := tr.TraceBatchStart(context.Background(), nil, pgx.TraceBatchStartData{})
	tr.TraceBatchQuery(ctx, nil, pgx.TraceBatchQueryData{})
	tr.TraceBatchEnd(ctx, nil, pgx.TraceBatchEndData{})

	spans := rec.Ended()
	if len(spans) != 1 {
		t.Fatalf("ended spans = %d, want 1", len(spans))
	}
	if spans[0].Name() != "db.batch" {
		t.Errorf("span name = %q, want db.batch", spans[0].Name())
	}
}

func TestSanitizeSQLRedactsAndBounds(t *testing.T) {
	got := sanitizeSQL("INSERT INTO t (a, b) VALUES ('x''y', 1) /* note */")
	if strings.Contains(got, "x'y") || strings.Contains(got, "note") {
		t.Errorf("sanitizeSQL kept a literal/comment: %q", got)
	}
	long := "SELECT " + strings.Repeat("col, ", 400)
	if out := sanitizeSQL(long); len(out) > 503 || !strings.HasSuffix(out, "...") {
		t.Errorf("sanitizeSQL did not bound output: len=%d", len(out))
	}
}

func TestOperationVerb(t *testing.T) {
	cases := map[string]string{
		"select 1": "SELECT",
		"  (with x as (select 1) select * from x)": "WITH",
		"INSERT INTO t":        "INSERT",
		"/* c */ update t":     "UPDATE",
		"-- c\n delete from t": "DELETE",
	}
	for sql, want := range cases {
		if got := operation(sql); got != want {
			t.Errorf("operation(%q) = %q, want %q", sql, got, want)
		}
	}
}
