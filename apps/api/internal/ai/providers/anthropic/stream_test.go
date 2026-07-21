package anthropic

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/ai/providers"
)

func sseServer(t *testing.T, events []string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		for _, e := range events {
			_, _ = w.Write([]byte("data: " + e + "\n\n"))
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
}

func drain(t *testing.T, ch <-chan providers.StreamChunk) []providers.StreamChunk {
	t.Helper()
	var chunks []providers.StreamChunk
	timeout := time.After(5 * time.Second)
	for {
		select {
		case c, ok := <-ch:
			if !ok {
				return chunks
			}
			chunks = append(chunks, c)
			if c.Done {
				return chunks
			}
		case <-timeout:
			t.Fatal("timed out waiting for the stream to complete")
		}
	}
}

func TestGenerateStream_EmitsTextDeltasThenADoneChunkWithTheFullResponse(t *testing.T) {
	server := sseServer(t, []string{
		`{"type":"message_start","message":{"model":"claude-sonnet-5","usage":{"input_tokens":10}}}`,
		`{"type":"content_block_delta","delta":{"type":"text_delta","text":"Hel"}}`,
		`{"type":"content_block_delta","delta":{"type":"text_delta","text":"lo"}}`,
		`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":5}}`,
	})
	defer server.Close()

	p := New(Config{APIKey: "key", BaseURL: server.URL})
	ch, err := p.GenerateStream(context.Background(), providers.GenerateRequest{UserPrompt: "hi"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	chunks := drain(t, ch)
	var text strings.Builder
	var final providers.StreamChunk
	for _, c := range chunks {
		if !c.Done {
			text.WriteString(c.Text)
		} else {
			final = c
		}
	}
	if text.String() != "Hello" {
		t.Errorf("streamed text = %q, want %q", text.String(), "Hello")
	}
	if !final.Done {
		t.Fatal("expected a terminal chunk with Done=true")
	}
	if final.Response.Content != "Hello" {
		t.Errorf("final Response.Content = %q, want the fully assembled text", final.Response.Content)
	}
	if final.Response.PromptTokens != 10 || final.Response.OutputTokens != 5 || final.Response.TotalTokens != 15 {
		t.Errorf("final usage = %+v, want prompt=10 output=5 total=15", final.Response)
	}
	if final.Response.FinishReason != "end_turn" {
		t.Errorf("FinishReason = %q, want end_turn", final.Response.FinishReason)
	}
}

func TestGenerateStream_PropagatesAMidStreamError(t *testing.T) {
	server := sseServer(t, []string{
		`{"type":"content_block_delta","delta":{"type":"text_delta","text":"partial"}}`,
		`{"type":"error","error":{"message":"overloaded"}}`,
	})
	defer server.Close()

	p := New(Config{APIKey: "key", BaseURL: server.URL})
	ch, err := p.GenerateStream(context.Background(), providers.GenerateRequest{UserPrompt: "hi"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	chunks := drain(t, ch)
	last := chunks[len(chunks)-1]
	if !last.Done || last.Err == nil {
		t.Fatalf("expected the stream to terminate with a Done chunk carrying an error, got %+v", last)
	}
	if !strings.Contains(last.Err.Error(), "overloaded") {
		t.Errorf("error = %v, want it to mention the provider's error message", last.Err)
	}
}

func TestGenerateStream_IgnoresUnparseableKeepAliveLines(t *testing.T) {
	server := sseServer(t, []string{
		`not valid json`,
		`{"type":"content_block_delta","delta":{"type":"text_delta","text":"ok"}}`,
	})
	defer server.Close()

	p := New(Config{APIKey: "key", BaseURL: server.URL})
	ch, err := p.GenerateStream(context.Background(), providers.GenerateRequest{UserPrompt: "hi"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	chunks := drain(t, ch)
	found := false
	for _, c := range chunks {
		if c.Text == "ok" {
			found = true
		}
	}
	if !found {
		t.Error("expected the valid delta after a garbage keep-alive line to still be delivered")
	}
}

func TestGenerateStream_NonOKStatusReturnsAnErrorBeforeStreaming(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid api key"}}`))
	}))
	defer server.Close()

	p := New(Config{APIKey: "bad-key", BaseURL: server.URL})
	if _, err := p.GenerateStream(context.Background(), providers.GenerateRequest{UserPrompt: "hi"}); err == nil {
		t.Error("expected a non-200 response to fail before ever returning a channel")
	}
}
