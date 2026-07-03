package chunking

import (
	"fmt"
	"strings"
)

// Chunk represents a single ordered segment of a document.
type Chunk struct {
	ID       string // zero-indexed: "chunk_0", "chunk_1", ...
	Index    int
	Text     string
	TokenEst int // approximate token count (chars/4)
}

// Chunker is the interface all chunking strategies must satisfy.
type Chunker interface {
	// Chunk splits text into ordered, overlapping segments.
	Chunk(text string) ([]Chunk, error)
	// Strategy returns a human-readable name for the strategy.
	Strategy() string
}

// RecursiveChunkerConfig controls chunking behaviour.
type RecursiveChunkerConfig struct {
	// MaxTokens is the maximum estimated token count per chunk.
	// Estimated as len(text)/4 (a common approximation).
	MaxTokens int
	// Overlap is the number of characters to repeat at the start of the next chunk
	// to preserve cross-boundary context.
	Overlap int
}

// DefaultConfig provides safe defaults for the MVP.
var DefaultConfig = RecursiveChunkerConfig{
	MaxTokens: 800,  // ~3200 chars — safe for GLM 4k context window
	Overlap:   100,  // 100 char overlap preserves sentence continuity
}

// RecursiveChunker splits text by paragraphs first, then by sentences,
// then by characters — always ensuring each chunk is within the token budget.
type RecursiveChunker struct {
	cfg RecursiveChunkerConfig
}

// NewRecursiveChunker creates a RecursiveChunker with the provided config.
func NewRecursiveChunker(cfg RecursiveChunkerConfig) Chunker {
	return &RecursiveChunker{cfg: cfg}
}

func (c *RecursiveChunker) Strategy() string {
	return "recursive"
}

func (c *RecursiveChunker) Chunk(text string) ([]Chunk, error) {
	if strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("cannot chunk empty text")
	}

	maxChars := c.cfg.MaxTokens * 4

	// Split into natural segments using a priority hierarchy:
	// 1. Double newlines (paragraphs)
	// 2. Single newlines
	// 3. Sentence boundaries (. ! ?)
	// 4. Fallback: hard character split
	segments := splitByPriority(text, maxChars)

	var chunks []Chunk
	var current strings.Builder
	currentChars := 0

	flush := func() {
		raw := strings.TrimSpace(current.String())
		if raw == "" {
			return
		}
		idx := len(chunks)
		chunks = append(chunks, Chunk{
			ID:       fmt.Sprintf("chunk_%d", idx),
			Index:    idx,
			Text:     raw,
			TokenEst: len(raw) / 4,
		})
		current.Reset()
		currentChars = 0
	}

	for _, seg := range segments {
		segLen := len(seg)
		if currentChars+segLen > maxChars && currentChars > 0 {
			flush()
			// Overlap: carry last `overlap` chars into the next chunk
			if c.cfg.Overlap > 0 && len(chunks) > 0 {
				lastChunk := chunks[len(chunks)-1].Text
				overlapText := ""
				if len(lastChunk) > c.cfg.Overlap {
					overlapText = lastChunk[len(lastChunk)-c.cfg.Overlap:]
				} else {
					overlapText = lastChunk
				}
				current.WriteString(overlapText)
				currentChars = len(overlapText)
			}
		}
		current.WriteString(seg)
		currentChars += segLen
	}
	flush()

	return chunks, nil
}

// splitByPriority splits text using a hierarchy of natural boundaries.
func splitByPriority(text string, maxChars int) []string {
	// Try paragraph split first
	parts := strings.Split(text, "\n\n")
	var result []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if len(p) <= maxChars {
			result = append(result, p+"\n\n")
			continue
		}
		// Too long — try sentence split
		sentences := splitBySentence(p, maxChars)
		result = append(result, sentences...)
	}
	return result
}

func splitBySentence(text string, maxChars int) []string {
	// Simple sentence splitter on . ! ?
	var result []string
	var buf strings.Builder
	runes := []rune(text)
	for i, r := range runes {
		buf.WriteRune(r)
		isBoundary := (r == '.' || r == '!' || r == '?') &&
			(i+1 >= len(runes) || runes[i+1] == ' ' || runes[i+1] == '\n')
		if isBoundary || buf.Len() >= maxChars {
			s := strings.TrimSpace(buf.String())
			if s != "" {
				result = append(result, s+" ")
			}
			buf.Reset()
		}
	}
	if remaining := strings.TrimSpace(buf.String()); remaining != "" {
		result = append(result, remaining+" ")
	}
	return result
}
