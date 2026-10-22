package extractor_test

import (
	"context"
	"strings"
	"testing"

	"company-brain/api/internal/infrastructure/extractor"
)

// A note or export written as a single very long line is read in full.
func TestTextExtractor_ReadsAVeryLongSingleLine(t *testing.T) {
	line := strings.Repeat("quarterly planning review ", 200000) // about 5 MB, no newline
	doc, err := extractor.NewTextExtractor().Extract(context.Background(), strings.NewReader(line))
	if err != nil {
		t.Fatalf("a %d-byte line failed: %v", len(line), err)
	}
	if doc.WordCount != 600000 || !strings.HasPrefix(doc.RawText, "quarterly planning review") {
		t.Errorf("words = %d, want 600000", doc.WordCount)
	}
}
