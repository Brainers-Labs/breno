package extractor_test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"company-brain/api/internal/infrastructure/extractor"
)

func TestTextExtractor_Supports(t *testing.T) {
	e := extractor.NewTextExtractor()
	tests := []struct {
		mime    string
		support bool
	}{
		{"text/plain", true},
		{"text/markdown", true},
		{"text/x-markdown", true},
		{"application/pdf", false},
		{"application/json", false},
	}
	for _, tt := range tests {
		if got := e.Supports(tt.mime); got != tt.support {
			t.Errorf("TextExtractor.Supports(%q) = %v, want %v", tt.mime, got, tt.support)
		}
	}
}

func TestTextExtractor_Extract(t *testing.T) {
	e := extractor.NewTextExtractor()
	content := "Hello world\nThis is a test document\nThree lines of text"
	result, err := e.Extract(context.Background(), strings.NewReader(content))
	if err != nil {
		t.Fatalf("Extract() error = %v", err)
	}
	if result.WordCount == 0 {
		t.Error("expected non-zero word count")
	}
	if result.CharacterCount == 0 {
		t.Error("expected non-zero character count")
	}
	if !strings.Contains(result.RawText, "Hello world") {
		t.Error("expected raw text to contain 'Hello world'")
	}
}

func TestDocxExtractor_Supports(t *testing.T) {
	e := extractor.NewDocxExtractor()
	if !e.Supports("application/vnd.openxmlformats-officedocument.wordprocessingml.document") {
		t.Error("DocxExtractor should support docx MIME type")
	}
	if e.Supports("text/plain") {
		t.Error("DocxExtractor should not support text/plain")
	}
}

func TestPdfExtractor_Supports(t *testing.T) {
	e := extractor.NewPdfExtractor()
	if !e.Supports("application/pdf") {
		t.Error("PdfExtractor should support application/pdf")
	}
	if e.Supports("text/plain") {
		t.Error("PdfExtractor should not support text/plain")
	}
}

func TestExtractorRegistry_Resolve(t *testing.T) {
	reg := extractor.NewRegistry()
	reg.Register(extractor.NewTextExtractor())
	reg.Register(extractor.NewDocxExtractor())
	reg.Register(extractor.NewPdfExtractor())

	tests := []struct {
		mime    string
		wantErr bool
	}{
		{"text/plain", false},
		{"text/markdown", false},
		{"application/pdf", false},
		{"application/vnd.openxmlformats-officedocument.wordprocessingml.document", false},
		{"application/json", true},
		{"image/png", true},
	}

	for _, tt := range tests {
		_, err := reg.Resolve(tt.mime)
		if (err != nil) != tt.wantErr {
			t.Errorf("Resolve(%q) error = %v, wantErr %v", tt.mime, err, tt.wantErr)
		}
	}
}

func TestSanitizeText(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"clean text unchanged", "Hello world", "Hello world"},
		{"strips NUL bytes", "Hello\x00 world\x00", "Hello world"},
		{"repairs invalid UTF-8", "Hello \xff\xfe world", "Hello  world"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractor.SanitizeText(tt.input)
			if got != tt.want {
				t.Errorf("SanitizeText(%q) = %q, want %q", tt.input, got, tt.want)
			}
			if !utf8.ValidString(got) {
				t.Errorf("SanitizeText(%q) produced invalid UTF-8: %q", tt.input, got)
			}
		})
	}
}

func TestHashGeneration_Deterministic(t *testing.T) {
	content := []byte("Hello, Company Brain!")
	hash1 := fmt.Sprintf("%x", sha256.Sum256(content))
	hash2 := fmt.Sprintf("%x", sha256.Sum256(content))

	if hash1 != hash2 {
		t.Errorf("SHA-256 hashing is not deterministic: %s != %s", hash1, hash2)
	}

	differentContent := []byte("Different content")
	hash3 := fmt.Sprintf("%x", sha256.Sum256(differentContent))
	if hash1 == hash3 {
		t.Error("different content should produce different hashes")
	}
}
