package extractor_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"company-brain/api/internal/infrastructure/extractor"
)

// splitContentPDF builds a one-page PDF whose /Contents is an ARRAY of streams,
// as many real PDFs (arXiv papers among them) are: the words of one sentence
// sit in separate streams.
func splitContentPDF(parts ...string) []byte {
	var out bytes.Buffer
	var offs []int
	obj := func(body string) {
		offs = append(offs, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(offs), body)
	}
	out.WriteString("%PDF-1.4\n")
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	var refs []string
	for i := range parts {
		refs = append(refs, fmt.Sprintf("%d 0 R", 5+i))
	}
	obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents [%s] /Resources << /Font << /F1 4 0 R >> >> >>", strings.Join(refs, " ")))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	for _, p := range parts {
		obj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(p), p))
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF", len(offs)+1, xref)
	return out.Bytes()
}

// A page whose content is split over several streams is read in full, in order.
func TestPDFPageContentSplitOverSeveralStreams(t *testing.T) {
	pdf := splitContentPDF(
		"BT /F1 12 Tf 40 700 Td (The quarterly planning review covers) Tj ET",
		"BT /F1 12 Tf 40 680 Td (budget, hiring and the launch checklist for October.) Tj ET",
	)
	doc, err := extractor.NewPdfExtractor().Extract(context.Background(), bytes.NewReader(pdf))
	if err != nil {
		t.Fatalf("a page with a /Contents array failed: %v", err)
	}
	first := strings.Index(doc.RawText, "quarterly planning")
	second := strings.Index(doc.RawText, "launch checklist")
	if first < 0 || second < 0 || first > second {
		t.Fatalf("text = %q: both streams must be read, in order", doc.RawText)
	}
}
