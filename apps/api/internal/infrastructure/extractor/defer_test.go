package extractor_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"company-brain/api/internal/infrastructure/extractor"
)

// textPDF builds a one-page PDF with a real text layer.
func textPDF(text string) []byte {
	var out bytes.Buffer
	var offs []int
	obj := func(body string) {
		offs = append(offs, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(offs), body)
	}
	out.WriteString("%PDF-1.4\n")
	stream := fmt.Sprintf("BT /F1 12 Tf 40 700 Td (%s) Tj ET", text)
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	obj("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>")
	obj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF", len(offs)+1, xref)
	return out.Bytes()
}

func TestScannedPDFIsDeferredWhenAskedAndReadOtherwise(t *testing.T) {
	scan := fixture(t, "scanned.pdf")

	ocr := &stubOCR{}
	e := extractor.NewPdfExtractorWithOCR(ocr)
	doc, err := e.Extract(extractor.WithDeferSlow(context.Background()), bytes.NewReader(scan))
	if !errors.Is(err, extractor.ErrDeferred) {
		t.Fatalf("err = %v, want ErrDeferred", err)
	}
	if ocr.calls.Load() != 0 {
		t.Errorf("OCR ran %d times inside a deferred extraction", ocr.calls.Load())
	}
	if doc.PageCount != 2 {
		t.Errorf("deferred doc reports %d pages, want 2", doc.PageCount)
	}

	got, err := e.Extract(context.Background(), bytes.NewReader(scan))
	if err != nil || got.RawText == "" || ocr.calls.Load() == 0 {
		t.Fatalf("a normal extraction must read the pages: err=%v text=%q ocr calls=%d", err, got.RawText, ocr.calls.Load())
	}
}

// Deferral is only for slow work: a PDF with a text layer is read at once.
func TestTextPDFIsNeverDeferred(t *testing.T) {
	e := extractor.NewPdfExtractorWithOCR(&stubOCR{})
	doc, err := e.Extract(extractor.WithDeferSlow(context.Background()),
		bytes.NewReader(textPDF("The quarterly planning review covers budget, hiring and the launch checklist for October.")))
	if err != nil || !strings.Contains(doc.RawText, "quarterly planning") {
		t.Fatalf("a text PDF must be read inline: err=%v text=%q", err, doc.RawText)
	}
}

// With no OCR provider a scan still fails with the clear message, not a silent deferral.
func TestScanWithoutOCRIsNotDeferred(t *testing.T) {
	_, err := extractor.NewPdfExtractor().Extract(extractor.WithDeferSlow(context.Background()), bytes.NewReader(fixture(t, "scanned.pdf")))
	if errors.Is(err, extractor.ErrDeferred) || !errors.Is(err, extractor.ErrOCRUnavailable) {
		t.Fatalf("err = %v, want ErrOCRUnavailable at upload, not a deferral", err)
	}
}

type countingTranscriber struct{ calls int }

func (c *countingTranscriber) TranscribeFile(context.Context, string) (string, int, error) {
	c.calls++
	return "hello", 10, nil
}

func TestAudioIsDeferredWhenAsked(t *testing.T) {
	tr := &countingTranscriber{}
	e := extractor.NewAudioExtractor(tr)
	_, err := e.Extract(extractor.WithDeferSlow(context.Background()), bytes.NewReader([]byte("ID3 not really audio")))
	if !errors.Is(err, extractor.ErrDeferred) || tr.calls != 0 {
		t.Fatalf("err=%v calls=%d, want ErrDeferred and no transcription", err, tr.calls)
	}
	if _, err := e.Extract(context.Background(), bytes.NewReader([]byte("ID3 not really audio"))); err != nil || tr.calls != 1 {
		t.Fatalf("a normal extraction must transcribe: err=%v calls=%d", err, tr.calls)
	}
}
