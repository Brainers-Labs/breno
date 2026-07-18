package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

type recordingSink struct {
	calls []struct {
		action, resourceType, outcome string
	}
}

func (s *recordingSink) Log(_ context.Context, action, resourceType, _ string, _, _ map[string]interface{}, outcome string, _ int, _ *http.Request) {
	s.calls = append(s.calls, struct{ action, resourceType, outcome string }{action, resourceType, outcome})
}

func TestAuditMiddleware(t *testing.T) {
	sink := &recordingSink{}
	mw := NewAuditMiddleware(sink).For("meeting")

	handler := func(status int) http.Handler {
		return mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
		}))
	}

	// GET is a read — not audited.
	handler(200).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/meetings", nil))
	if len(sink.calls) != 0 {
		t.Fatalf("GET should not be audited, got %d calls", len(sink.calls))
	}

	// A successful POST is audited with outcome=success.
	handler(201).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/meetings", nil))
	if len(sink.calls) != 1 || sink.calls[0].outcome != "success" || sink.calls[0].resourceType != "meeting" {
		t.Fatalf("unexpected audit after POST: %+v", sink.calls)
	}
	if sink.calls[0].action != "POST /meetings" {
		t.Fatalf("unexpected action: %q", sink.calls[0].action)
	}

	// A 4xx POST is audited with outcome=failure.
	handler(403).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/meetings", nil))
	if len(sink.calls) != 2 || sink.calls[1].outcome != "failure" {
		t.Fatalf("a failed POST should be audited as failure: %+v", sink.calls)
	}
}
