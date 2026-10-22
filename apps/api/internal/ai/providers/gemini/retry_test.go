package gemini

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"company-brain/api/internal/ai/providers"
)

func okBody(content string) chatResponse {
	return chatResponse{
		Model: "m",
		Choices: []struct {
			Message      chatMessage `json:"message"`
			FinishReason string      `json:"finish_reason"`
		}{{Message: chatMessage{Role: "assistant", Content: content}, FinishReason: "stop"}},
	}
}

// noSleep records the waits a retry loop asks for without actually waiting.
func noSleep(waits *[]time.Duration) func(context.Context, time.Duration) error {
	return func(_ context.Context, d time.Duration) error {
		*waits = append(*waits, d)
		return nil
	}
}

// A rate-limited call must be retried and then succeed. With parallel section
// analysis a 429 is routine, and before this the call failed at once (the
// section was then skipped or sent to the fallback model).
func TestGenerate_RetriesRateLimitThenSucceeds(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) <= 2 {
			w.Header().Set("Retry-After", "3")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"quota"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(okBody("done"))
	}))
	defer server.Close()

	var waits []time.Duration
	p := New(Config{APIKey: "k", BaseURL: server.URL})
	p.sleep = noSleep(&waits)

	resp, err := p.Generate(context.Background(), providers.GenerateRequest{UserPrompt: "hi"})
	if err != nil {
		t.Fatalf("expected success after retries, got %v", err)
	}
	if resp.Content != "done" {
		t.Errorf("Content = %q, want done", resp.Content)
	}
	if got := atomic.LoadInt32(&calls); got != 3 {
		t.Errorf("server saw %d calls, want 3 (two 429s then success)", got)
	}
	if len(waits) != 2 {
		t.Fatalf("waited %d times, want 2", len(waits))
	}
	for i, w := range waits {
		if w < 3*time.Second {
			t.Errorf("wait %d = %v, want at least the server's Retry-After of 3s", i, w)
		}
	}
}

// A bad key or a malformed request will not improve with time: fail at once.
func TestGenerate_DoesNotRetryClientErrors(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	var waits []time.Duration
	p := New(Config{APIKey: "bad", BaseURL: server.URL})
	p.sleep = noSleep(&waits)

	if _, err := p.Generate(context.Background(), providers.GenerateRequest{UserPrompt: "hi"}); err == nil {
		t.Fatal("expected an error")
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Errorf("server saw %d calls, want exactly 1 (a 401 is not retried)", got)
	}
	if len(waits) != 0 {
		t.Errorf("waited %d times, want 0", len(waits))
	}
}

// An outage that does not clear must still end, with every attempt counted.
func TestGenerate_GivesUpAfterMaxAttempts(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("overloaded"))
	}))
	defer server.Close()

	var waits []time.Duration
	p := New(Config{APIKey: "k", BaseURL: server.URL})
	p.sleep = noSleep(&waits)

	_, err := p.Generate(context.Background(), providers.GenerateRequest{UserPrompt: "hi"})
	if err == nil {
		t.Fatal("expected an error")
	}
	if got := atomic.LoadInt32(&calls); got != maxAttempts {
		t.Errorf("server saw %d calls, want %d", got, maxAttempts)
	}
	if !strings.Contains(err.Error(), "503") || !strings.Contains(err.Error(), "attempts") {
		t.Errorf("error %q should name the status and the attempt count", err)
	}
	// Backoff grows between attempts.
	for i := 1; i < len(waits); i++ {
		if waits[i] <= waits[i-1]-waits[i-1]/4 {
			t.Errorf("waits did not grow: %v", waits)
			break
		}
	}
}

// A dropped connection is retried like a 503.
func TestGenerate_RetriesDroppedConnection(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) == 1 {
			hj, _ := w.(http.Hijacker)
			conn, _, _ := hj.Hijack()
			conn.Close() // the client sees the connection die mid-request
			return
		}
		_ = json.NewEncoder(w).Encode(okBody("recovered"))
	}))
	defer server.Close()

	var waits []time.Duration
	p := New(Config{APIKey: "k", BaseURL: server.URL})
	p.sleep = noSleep(&waits)

	resp, err := p.Generate(context.Background(), providers.GenerateRequest{UserPrompt: "hi"})
	if err != nil {
		t.Fatalf("expected recovery after a dropped connection, got %v", err)
	}
	if resp.Content != "recovered" || atomic.LoadInt32(&calls) != 2 {
		t.Errorf("content=%q calls=%d, want recovered after 2 calls", resp.Content, atomic.LoadInt32(&calls))
	}
}

// Cancelling while waiting between attempts returns promptly with the context's error.
func TestGenerate_StopsWhenContextIsCancelledDuringBackoff(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	p := New(Config{APIKey: "k", BaseURL: server.URL})
	p.sleep = func(ctx context.Context, d time.Duration) error {
		cancel()
		return ctx.Err()
	}

	_, err := p.Generate(ctx, providers.GenerateRequest{UserPrompt: "hi"})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestRetryDelay_HonoursRetryAfterAndCaps(t *testing.T) {
	if d := retryDelay(1, "7"); d < 7*time.Second {
		t.Errorf("delay %v ignores Retry-After 7", d)
	}
	if d := retryDelay(1, ""); d < baseBackoff || d > baseBackoff+baseBackoff/4+time.Millisecond {
		t.Errorf("first backoff %v not within base..base+25%%", d)
	}
	if d := retryDelay(10, "9999"); d > maxBackoff+maxBackoff/4+time.Millisecond {
		t.Errorf("delay %v exceeds the cap", d)
	}
}
