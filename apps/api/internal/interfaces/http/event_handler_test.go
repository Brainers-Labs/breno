package http

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	appEvents "company-brain/api/internal/events"
	"github.com/google/uuid"
)

func newTestEventHandler() *EventHandler {
	return NewEventHandler(appEvents.NewAsynchronousEventBus(nil, slog.Default()), appEvents.NewEventSourcedStore(nil), nil)
}

func TestEventHandler_PostPublish_InvalidJSONBody(t *testing.T) {
	h := newTestEventHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/events/publish", bytes.NewBufferString("{not json"))
	rec := httptest.NewRecorder()

	h.PostPublish(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestEventHandler_PostPublish_RequiresIdentity(t *testing.T) {
	h := newTestEventHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/events/publish", bytes.NewBufferString(`{"type":"test"}`))
	rec := httptest.NewRecorder()

	h.PostPublish(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestEventHandler_GetReplay_RequiresIdentity(t *testing.T) {
	h := newTestEventHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/events/replay", nil)
	rec := httptest.NewRecorder()

	h.GetReplay(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestEventHandler_GetTrace_RequiresIdentity(t *testing.T) {
	h := newTestEventHandler()
	req := withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/events/trace/x", nil), "correlation_id", uuid.New().String())
	rec := httptest.NewRecorder()

	h.GetTrace(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestEventHandler_GetTrace_InvalidCorrelationID(t *testing.T) {
	h := newTestEventHandler()
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/events/trace/x", nil), "correlation_id", "not-a-uuid"), uuid.New())
	rec := httptest.NewRecorder()

	h.GetTrace(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a malformed correlation id, got %d", rec.Code)
	}
}

func TestEventHandler_GetDLQ_RequiresIdentity(t *testing.T) {
	h := newTestEventHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/events/dlq", nil)
	rec := httptest.NewRecorder()

	h.GetDLQ(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestEventHandler_GetTriggers_RequiresIdentity(t *testing.T) {
	h := newTestEventHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/events/triggers", nil)
	rec := httptest.NewRecorder()

	h.GetTriggers(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestEventHandler_PostTrigger_RequiresIdentity(t *testing.T) {
	h := newTestEventHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/events/triggers", bytes.NewBufferString(`{}`))
	rec := httptest.NewRecorder()

	h.PostTrigger(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestEventHandler_PostTrigger_MissingNameOrPattern(t *testing.T) {
	cases := []string{`{}`, `{"name":"x"}`, `{"pattern":"y"}`}
	for _, body := range cases {
		h := newTestEventHandler()
		req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/events/triggers", bytes.NewBufferString(body)), uuid.New())
		rec := httptest.NewRecorder()

		h.PostTrigger(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("body %q: expected 400, got %d", body, rec.Code)
		}
	}
}

// ServeHTTPStream is a long-lived SSE loop — the real risk here is a
// goroutine/registration leak if it doesn't clean up its entry in
// streamClients when the client disconnects. This confirms the initial
// handshake writes, and that cancelling the request context actually
// unblocks the handler and deregisters the client rather than leaking it.
func TestEventHandler_ServeHTTPStream_InitialHandshakeAndCleanShutdown(t *testing.T) {
	h := newTestEventHandler()
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/api/v1/events/stream", nil).WithContext(ctx)
	rec := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		h.ServeHTTPStream(rec, req)
		close(done)
	}()

	// Give the handler a moment to register and write the handshake.
	time.Sleep(50 * time.Millisecond)
	h.mu.RLock()
	clients := len(h.streamClients)
	h.mu.RUnlock()
	if clients != 1 {
		t.Fatalf("expected 1 registered stream client while connected, got %d", clients)
	}

	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ServeHTTPStream did not return after context cancellation — likely goroutine leak")
	}

	h.mu.RLock()
	clientsAfter := len(h.streamClients)
	h.mu.RUnlock()
	if clientsAfter != 0 {
		t.Errorf("expected the client to be deregistered after disconnect, got %d remaining", clientsAfter)
	}

	if !strings.Contains(rec.Body.String(), "event: connected") {
		t.Error("expected the initial SSE handshake to be written")
	}
}
