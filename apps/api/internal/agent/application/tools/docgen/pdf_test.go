package docgen

import (
	"bytes"
	"testing"
)

func TestGenerateReportPDF_ProducesValidPDF(t *testing.T) {
	data, err := GenerateReportPDF("Q3 Report", []Section{
		{Heading: "Summary", Body: "First paragraph.\n\nSecond paragraph."},
		{Heading: "Risks", Body: "- First risk\n- Second risk"},
		{Heading: "Steps", Body: "1. Do this\n2. Then this"},
		{Heading: "Findings", Body: "| Metric | Value |\n|---|---|\n| Docs | 12 |"},
		{Heading: "Notes", Body: `Contains "quotes", an & ampersand, and a <tag> literal.`},
	})
	if err != nil {
		t.Fatalf("GenerateReportPDF: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("output does not start with the PDF file signature %%PDF-, got first bytes: %q", data[:minInt(20, len(data))])
	}
	if !bytes.HasSuffix(bytes.TrimRight(data, "\n\r"), []byte("%%EOF")) {
		t.Error("expected the PDF to end with the standard EOF trailer")
	}
	if len(data) < 500 {
		t.Errorf("PDF output suspiciously small (%d bytes) for a 5-section report", len(data))
	}
}

func TestGenerateReportPDF_EmptySectionsStillProducesValidPDF(t *testing.T) {
	data, err := GenerateReportPDF("Empty Report", nil)
	if err != nil {
		t.Fatalf("GenerateReportPDF: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatal("expected a valid PDF signature even with no sections")
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
