package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// With no Redis configured, the middleware must be transparent: requests pass
// through and are served exactly once (the replay path is exercised against a
// live Redis in integration).
func TestIdempotency_PassthroughWithoutRedis(t *testing.T) {
	m := NewIdempotency(nil)
	calls := 0
	h := m.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest("POST", "/x", nil)
		req.Header.Set("Idempotency-Key", "same-key")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d", rec.Code)
		}
	}
	if calls != 2 {
		t.Errorf("without Redis the handler should run each time, got %d calls", calls)
	}
}

func TestCaptureWriter_RecordsStatusAndBody(t *testing.T) {
	rec := httptest.NewRecorder()
	cw := &captureWriter{ResponseWriter: rec, status: http.StatusOK}
	cw.WriteHeader(http.StatusAccepted)
	_, _ = cw.Write([]byte("hello"))

	if cw.status != http.StatusAccepted {
		t.Errorf("expected captured status 202, got %d", cw.status)
	}
	if cw.buf.String() != "hello" {
		t.Errorf("expected captured body, got %q", cw.buf.String())
	}
	if rec.Body.String() != "hello" {
		t.Errorf("body should also reach the client, got %q", rec.Body.String())
	}
}
