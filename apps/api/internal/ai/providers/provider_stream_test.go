package providers

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type blockingProvider struct{ content string }

func (b *blockingProvider) Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error) {
	return GenerateResponse{Content: b.content, TotalTokens: 3, ModelUsed: "mock"}, nil
}
func (b *blockingProvider) Health(ctx context.Context) error { return nil }
func (b *blockingProvider) Name() string                     { return "mock-blocking" }

type streamingProvider struct {
	blockingProvider
	chunks []string
	fail   bool
}

func (s *streamingProvider) GenerateStream(ctx context.Context, req GenerateRequest) (<-chan StreamChunk, error) {
	ch := make(chan StreamChunk, len(s.chunks)+1)
	go func() {
		defer close(ch)
		var full strings.Builder
		for _, c := range s.chunks {
			full.WriteString(c)
			ch <- StreamChunk{Text: c}
		}
		if s.fail {
			ch <- StreamChunk{Done: true, Err: errors.New("boom")}
			return
		}
		ch <- StreamChunk{Done: true, Response: GenerateResponse{Content: full.String(), ModelUsed: "mock-streaming"}}
	}()
	return ch, nil
}

// TestGenerateStreamOrFallback_NonStreamingProvider proves the fallback: a
// provider without native streaming still yields the one-chunk-then-done
// shape, so callers have a single code path.
func TestGenerateStreamOrFallback_NonStreamingProvider(t *testing.T) {
	p := &blockingProvider{content: "full answer"}
	ch, err := GenerateStreamOrFallback(context.Background(), p, GenerateRequest{})
	if err != nil {
		t.Fatalf("fallback stream: %v", err)
	}

	var texts []string
	var final GenerateResponse
	for chunk := range ch {
		if chunk.Done {
			if chunk.Err != nil {
				t.Fatalf("unexpected terminal error: %v", chunk.Err)
			}
			final = chunk.Response
			continue
		}
		texts = append(texts, chunk.Text)
	}
	if strings.Join(texts, "") != "full answer" {
		t.Errorf("chunk text = %q, want full answer", strings.Join(texts, ""))
	}
	if final.Content != "full answer" || final.TotalTokens != 3 {
		t.Errorf("terminal response = %+v", final)
	}
}

// TestGenerateStreamOrFallback_StreamingProvider proves ordered incremental
// delivery and that the terminal chunk carries the assembled response.
func TestGenerateStreamOrFallback_StreamingProvider(t *testing.T) {
	p := &streamingProvider{chunks: []string{"The ", "answer ", "is 42."}}
	ch, err := GenerateStreamOrFallback(context.Background(), p, GenerateRequest{})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}

	var got strings.Builder
	var final GenerateResponse
	doneSeen := 0
	for chunk := range ch {
		if chunk.Done {
			doneSeen++
			final = chunk.Response
			continue
		}
		got.WriteString(chunk.Text)
	}
	if doneSeen != 1 {
		t.Fatalf("terminal chunks = %d, want exactly 1", doneSeen)
	}
	if got.String() != "The answer is 42." || final.Content != got.String() {
		t.Errorf("streamed %q, final %q", got.String(), final.Content)
	}
}

// TestGenerateStreamOrFallback_MidStreamError proves a failure surfaces on
// the terminal chunk rather than being silently swallowed.
func TestGenerateStreamOrFallback_MidStreamError(t *testing.T) {
	p := &streamingProvider{chunks: []string{"partial "}, fail: true}
	ch, _ := GenerateStreamOrFallback(context.Background(), p, GenerateRequest{})

	var terminalErr error
	for chunk := range ch {
		if chunk.Done {
			terminalErr = chunk.Err
		}
	}
	if terminalErr == nil {
		t.Fatal("mid-stream failure did not surface on the terminal chunk")
	}
}
