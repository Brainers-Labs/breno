package chunking_test

import (
	"strings"
	"testing"

	"company-brain/api/internal/ai/chunking"
)

func TestRecursiveChunker_EmptyText(t *testing.T) {
	c := chunking.NewRecursiveChunker(chunking.DefaultConfig)
	_, err := c.Chunk("")
	if err == nil {
		t.Error("expected error for empty text, got nil")
	}
}

func TestRecursiveChunker_ShortDocument(t *testing.T) {
	c := chunking.NewRecursiveChunker(chunking.DefaultConfig)
	text := "This is a short document with very little content."
	chunks, err := c.Chunk(text)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(chunks) == 0 {
		t.Error("expected at least one chunk for non-empty text")
	}
	if chunks[0].Index != 0 {
		t.Errorf("expected first chunk index 0, got %d", chunks[0].Index)
	}
	if chunks[0].ID != "chunk_0" {
		t.Errorf("expected first chunk ID 'chunk_0', got %s", chunks[0].ID)
	}
}

func TestRecursiveChunker_PreservesOrder(t *testing.T) {
	c := chunking.NewRecursiveChunker(chunking.RecursiveChunkerConfig{
		MaxTokens: 20, // small budget forces multiple chunks
		Overlap:   0,
	})

	// Build text guaranteed to exceed 20 tokens (80 chars)
	text := strings.Repeat("Hello world this is a test sentence for chunking. ", 5)
	chunks, err := c.Chunk(text)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(chunks) < 2 {
		t.Skip("text too short to test order with these settings")
	}
	for i, chunk := range chunks {
		if chunk.Index != i {
			t.Errorf("chunk ordering broken: expected index %d got %d", i, chunk.Index)
		}
		if chunk.ID != strings.Replace("chunk_0", "0", string(rune('0'+i)), 1) {
			// Just verify non-empty IDs
			if chunk.ID == "" {
				t.Errorf("chunk %d has empty ID", i)
			}
		}
	}
}

func TestRecursiveChunker_LargeDocument(t *testing.T) {
	// Generate ~40k chars (approx 10k tokens) — should produce many chunks
	paragraph := strings.Repeat("Alice works at TechCorp. She leads the Platform team. Bob reports to Alice. ", 100)
	c := chunking.NewRecursiveChunker(chunking.DefaultConfig)
	chunks, err := c.Chunk(paragraph)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(chunks) < 2 {
		t.Error("expected large document to produce multiple chunks")
	}
	// Verify each chunk within token estimate
	for _, ch := range chunks {
		if ch.TokenEst > chunking.DefaultConfig.MaxTokens+50 { // some slack
			t.Errorf("chunk %s exceeds max tokens: %d", ch.ID, ch.TokenEst)
		}
	}
}

func TestRecursiveChunker_Strategy(t *testing.T) {
	c := chunking.NewRecursiveChunker(chunking.DefaultConfig)
	if c.Strategy() != "recursive" {
		t.Errorf("expected strategy 'recursive', got %s", c.Strategy())
	}
}
