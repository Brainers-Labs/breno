package extractor_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"company-brain/api/internal/infrastructure/extractor"
)

type fakeReader struct {
	text  string
	err   error
	calls int
}

func (f *fakeReader) ReadPDF(context.Context, []byte) (string, error) {
	f.calls++
	return f.text, f.err
}

var unparsablePDF = []byte("%PDF-1.5\n1 0 obj\n<< /Type /Catalog >>\nendobj\nthis file has no usable cross-reference data\n%%EOF")

// A PDF the parser cannot open is read by the whole-document reader instead of
// being refused.
func TestUnparsablePDFFallsBackToTheWholeDocumentReader(t *testing.T) {
	r := &fakeReader{text: "--- Page 1 ---\nAttention is all you need\n--- Page 2 ---\nModel architecture"}
	e := extractor.WithPDFReader(extractor.NewPdfExtractor(), r)

	doc, err := e.Extract(context.Background(), bytes.NewReader(unparsablePDF))
	if err != nil {
		t.Fatalf("err = %v, want the fallback to read it", err)
	}
	if !strings.Contains(doc.RawText, "Attention is all you need") || doc.PageCount != 2 || doc.Metadata["extractor"] != "pdf_gemini" {
		t.Errorf("doc = %+v", doc)
	}
	if r.calls != 1 {
		t.Errorf("reader called %d times, want 1", r.calls)
	}
}

// Inside an upload request the slow read is deferred, not run.
func TestUnparsablePDFIsDeferredInAnUploadRequest(t *testing.T) {
	r := &fakeReader{text: "text"}
	e := extractor.WithPDFReader(extractor.NewPdfExtractor(), r)
	_, err := e.Extract(extractor.WithDeferSlow(context.Background()), bytes.NewReader(unparsablePDF))
	if !errors.Is(err, extractor.ErrDeferred) || r.calls != 0 {
		t.Fatalf("err=%v calls=%d, want ErrDeferred and no read", err, r.calls)
	}
}

// When the fallback cannot help either, the person gets the parser's real error.
func TestUnparsablePDFKeepsTheOriginalErrorWhenTheReaderFails(t *testing.T) {
	for _, r := range []*fakeReader{{err: errors.New("quota")}, {text: "   "}} {
		e := extractor.WithPDFReader(extractor.NewPdfExtractor(), r)
		_, err := e.Extract(context.Background(), bytes.NewReader(unparsablePDF))
		if err == nil || !strings.Contains(err.Error(), "PDF") {
			t.Errorf("err = %v, want the parser's error", err)
		}
	}
}

// A PDF the parser reads is never sent to the fallback.
func TestParsablePDFNeverUsesTheFallback(t *testing.T) {
	r := &fakeReader{text: "from the fallback"}
	e := extractor.WithPDFReader(extractor.NewPdfExtractor(), r)
	doc, err := e.Extract(context.Background(), bytes.NewReader(textPDF("Quarterly planning review with enough words to count as a text layer for this page.")))
	if err != nil || r.calls != 0 || strings.Contains(doc.RawText, "fallback") {
		t.Fatalf("err=%v calls=%d text=%q", err, r.calls, doc.RawText)
	}
}
