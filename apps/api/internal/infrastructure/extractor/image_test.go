package extractor_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"company-brain/api/internal/infrastructure/extractor"
)

func TestImageVisionExtractor_Supports(t *testing.T) {
	e := extractor.NewImageVisionExtractor()

	tests := []struct {
		mime string
		want bool
	}{
		{"image/png", true},
		{"image/jpeg", true},
		{"image/jpg", true},
		{"image/webp", true},
		{"application/pdf", false},
		{"text/plain", false},
	}

	for _, tt := range tests {
		if got := e.Supports(tt.mime); got != tt.want {
			t.Errorf("Supports(%q) = %v, want %v", tt.mime, got, tt.want)
		}
	}
}

func TestImageVisionExtractor_Extract_WithMock(t *testing.T) {
	mockExtractedText := "Meeting Notes:\n- I'll send the proposal tomorrow by 5pm.\n- Action item for Sarah: review the slides."

	e := extractor.NewImageVisionExtractor(extractor.ImageVisionConfig{
		MockResponseFn: func(ctx context.Context, mime string, data []byte) (string, error) {
			if !strings.HasPrefix(mime, "image/") {
				t.Fatalf("unexpected mime in mock: %s", mime)
			}
			return mockExtractedText, nil
		},
	})

	// Fake PNG binary header
	pngData := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00}
	doc, err := e.Extract(context.Background(), bytes.NewReader(pngData))
	if err != nil {
		t.Fatalf("unexpected extract error: %v", err)
	}

	if doc.RawText != mockExtractedText {
		t.Errorf("got raw text %q, want %q", doc.RawText, mockExtractedText)
	}
	if doc.WordCount == 0 {
		t.Errorf("expected word count > 0, got %d", doc.WordCount)
	}
	if doc.Metadata["source_type"] != "screenshot" {
		t.Errorf("expected source_type 'screenshot', got %q", doc.Metadata["source_type"])
	}
}

func TestImageVisionExtractor_EmptyData(t *testing.T) {
	e := extractor.NewImageVisionExtractor()
	_, err := e.Extract(context.Background(), bytes.NewReader([]byte{}))
	if err == nil {
		t.Errorf("expected error for empty data, got nil")
	}
}
