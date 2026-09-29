package extractor_test

import (
	"bytes"
	"context"
	"errors"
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

func fakePNG() []byte { return []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00} }

// ExtractText must fail, never hand back the labeled placeholder as if it
// were real content, when nothing is configured to read the image.
func TestImageVisionExtractor_ExtractText_Unconfigured(t *testing.T) {
	e := extractor.NewImageVisionExtractor()
	if _, err := e.ExtractText(context.Background(), bytes.NewReader(fakePNG())); !errors.Is(err, extractor.ErrVisionUnavailable) {
		t.Fatalf("err = %v, want ErrVisionUnavailable", err)
	}
	// Extract (the document-ingestion path) keeps degrading to the labeled
	// placeholder instead of failing — that contract must not change.
	doc, err := e.Extract(context.Background(), bytes.NewReader(fakePNG()))
	if err != nil {
		t.Fatalf("Extract must never fail: %v", err)
	}
	if !strings.Contains(doc.RawText, "not configured") {
		t.Fatalf("Extract should degrade to a labeled placeholder, got %q", doc.RawText)
	}
}

func TestImageVisionExtractor_ExtractText_Success(t *testing.T) {
	// SanitizeText strips NUL/invalid UTF-8, not surrounding whitespace —
	// ExtractText matches that (the same sanitization Extract itself uses).
	e := extractor.NewImageVisionExtractor(extractor.ImageVisionConfig{
		MockResponseFn: func(context.Context, string, []byte) (string, error) { return "Order #1042, $120.00, Paid\x00", nil },
	})
	text, err := e.ExtractText(context.Background(), bytes.NewReader(fakePNG()))
	if err != nil || text != "Order #1042, $120.00, Paid" {
		t.Fatalf("text = %q, err = %v", text, err)
	}
}

// A provider that is configured but fails (or returns nothing usable) is a
// different, more specific case than "nothing configured" — but ExtractText
// must still refuse to return the failure as if it were the photo's content.
func TestImageVisionExtractor_ExtractText_ConfiguredButFails(t *testing.T) {
	for name, e := range map[string]*extractor.ImageVisionExtractor{
		"errors": extractor.NewImageVisionExtractor(extractor.ImageVisionConfig{
			MockResponseFn: func(context.Context, string, []byte) (string, error) { return "", errors.New("rate limited") },
		}),
		"empty": extractor.NewImageVisionExtractor(extractor.ImageVisionConfig{
			MockResponseFn: func(context.Context, string, []byte) (string, error) { return "", nil },
		}),
	} {
		if _, err := e.ExtractText(context.Background(), bytes.NewReader(fakePNG())); !errors.Is(err, extractor.ErrVisionUnavailable) {
			t.Fatalf("%s: err = %v, want ErrVisionUnavailable", name, err)
		}
	}
}
