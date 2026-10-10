package extractor_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"company-brain/api/internal/infrastructure/extractor"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v (regenerate with: cd testdata && go run gen_fixtures.go)", name, err)
	}
	return b
}

func TestPPTXExtractor_SlidesInOrderWithNotes(t *testing.T) {
	e := extractor.NewPPTXExtractor()
	if !e.Supports("application/vnd.openxmlformats-officedocument.presentationml.presentation") {
		t.Fatal("pptx MIME not supported")
	}
	doc, err := e.Extract(context.Background(), bytes.NewReader(fixture(t, "deck.pptx")))
	if err != nil {
		t.Fatal(err)
	}
	txt := doc.RawText
	for _, want := range []string{"## Slide 1", "Revenue grew 12 percent", "Speaker notes:", "Mention the Lisbon office opening", "## Slide 2", "hire two engineers"} {
		if !strings.Contains(txt, want) {
			t.Errorf("missing %q in:\n%s", want, txt)
		}
	}
	// Presentation order (sldIdLst) puts slide2.xml first.
	if strings.Index(txt, "Revenue") > strings.Index(txt, "hire two engineers") {
		t.Error("slides are not in presentation order")
	}
	if strings.Contains(txt, "Lisbon office opening\n1") {
		t.Error("notes slide-number field leaked into the text")
	}
	if doc.PageCount != 2 || doc.Metadata["title"] != "Quarterly Review" {
		t.Errorf("pages=%d title=%q", doc.PageCount, doc.Metadata["title"])
	}
}

func TestXLSXExtractor_TablesPerVisibleSheetWithRowCap(t *testing.T) {
	e := extractor.NewXLSXExtractor()
	doc, err := e.Extract(context.Background(), bytes.NewReader(fixture(t, "sheet.xlsx")))
	if err != nil {
		t.Fatal(err)
	}
	txt := doc.RawText
	for _, want := range []string{"## Sheet: Budget", "| Team | Q1 | Q2 |", "| Platform | 4000 | 4200 |", "## Sheet: Big", "more rows not included"} {
		if !strings.Contains(txt, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(txt, "secret lookup") {
		t.Error("hidden sheet was included")
	}
	if doc.Metadata["truncated"] != "true" {
		t.Errorf("truncated = %q, want true", doc.Metadata["truncated"])
	}
	if strings.Contains(txt, "| 2001 |") {
		t.Error("row cap not applied")
	}
}

func TestCSVExtractor_DelimiterBOMAndEscaping(t *testing.T) {
	e := extractor.NewCSVExtractor()
	if !e.Supports("text/csv") {
		t.Fatal("csv not supported")
	}
	doc, err := e.Extract(context.Background(), bytes.NewReader(fixture(t, "table.csv")))
	if err != nil {
		t.Fatal(err)
	}
	txt := doc.RawText
	for _, want := range []string{"| Name | City | Note |", `| Ada | London | wrote \| the first program |`, "| Grace | Arlington | multi line |"} {
		if !strings.Contains(txt, want) {
			t.Errorf("missing %q in:\n%s", want, txt)
		}
	}
	if strings.Contains(txt, "\xEF\xBB\xBF") {
		t.Error("BOM leaked")
	}
}

func TestCSVExtractor_RejectsEmpty(t *testing.T) {
	if _, err := extractor.NewCSVExtractor().Extract(context.Background(), strings.NewReader("\n\n")); err == nil {
		t.Error("want error for a CSV with no rows")
	}
}

func TestHTMLExtractor_ReadableTextWithoutScripts(t *testing.T) {
	e := extractor.NewHTMLExtractor()
	doc, err := e.Extract(context.Background(), bytes.NewReader(fixture(t, "page.html")))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"New hires get a laptop on day one.", "Security training"} {
		if !strings.Contains(doc.RawText, want) {
			t.Errorf("missing %q in:\n%s", want, doc.RawText)
		}
	}
	for _, bad := range []string{"hidden script", "color:red"} {
		if strings.Contains(doc.RawText, bad) {
			t.Errorf("leaked %q", bad)
		}
	}
	if doc.Metadata["title"] != "Onboarding guide" {
		t.Errorf("title = %q", doc.Metadata["title"])
	}
}

type stubTranscriber struct {
	text    string
	seconds int
	err     error
	gotExt  string
}

func (s *stubTranscriber) TranscribeFile(ctx context.Context, path string) (string, int, error) {
	s.gotExt = filepath.Ext(path)
	if _, err := os.Stat(path); err != nil {
		return "", 0, err
	}
	return s.text, s.seconds, s.err
}

func TestAudioExtractor_TranscriptBecomesText(t *testing.T) {
	stub := &stubTranscriber{text: "We agreed to ship on Friday.", seconds: 95}
	e := extractor.NewAudioExtractor(stub)
	for _, m := range []string{"audio/mpeg", "audio/mp4", "audio/wav", "audio/ogg"} {
		if !e.Supports(m) {
			t.Errorf("should support %s", m)
		}
	}
	doc, err := e.Extract(context.Background(), bytes.NewReader(fixture(t, "voice.wav")))
	if err != nil {
		t.Fatal(err)
	}
	if doc.RawText != "We agreed to ship on Friday." {
		t.Errorf("text = %q", doc.RawText)
	}
	if stub.gotExt != ".wav" {
		t.Errorf("temp file ext = %q, want .wav (providers infer format from it)", stub.gotExt)
	}
	if doc.PageCount != 2 || doc.Metadata["duration_seconds"] != "95" {
		t.Errorf("pages=%d meta=%v; want 2 started minutes", doc.PageCount, doc.Metadata)
	}
}

func TestAudioExtractor_ClearErrorWhenNotConfigured(t *testing.T) {
	e := extractor.NewAudioExtractor(nil)
	_, err := e.Extract(context.Background(), bytes.NewReader(fixture(t, "voice.wav")))
	if !errors.Is(err, extractor.ErrTranscriptionUnavailable) {
		t.Fatalf("err = %v, want ErrTranscriptionUnavailable", err)
	}
	if e.Available() {
		t.Error("Available() should be false")
	}
}

func TestAudioExtractor_EmptyTranscriptIsAnError(t *testing.T) {
	e := extractor.NewAudioExtractor(&stubTranscriber{text: "  "})
	if _, err := e.Extract(context.Background(), bytes.NewReader(fixture(t, "voice.wav"))); err == nil {
		t.Error("want error for an empty transcript")
	}
}

// stubOCR checks it was handed a real decodable image and returns fixed text.
type stubOCR struct {
	calls  atomic.Int32
	format atomic.Value
}

func (s *stubOCR) ExtractText(ctx context.Context, r io.Reader) (string, error) {
	s.calls.Add(1)
	_, format, err := image.Decode(r)
	if err != nil {
		return "", err
	}
	s.format.Store(format)
	return "Invoice 42 total due 100 EUR", nil
}

func TestPdfExtractor_OCRFallbackForScannedPDF(t *testing.T) {
	for _, tc := range []struct{ file, format string }{{"scanned.pdf", "png"}, {"scanned-jpeg.pdf", "jpeg"}} {
		t.Run(tc.file, func(t *testing.T) {
			ocr := &stubOCR{}
			doc, err := extractor.NewPdfExtractorWithOCR(ocr).Extract(context.Background(), bytes.NewReader(fixture(t, tc.file)))
			if err != nil {
				t.Fatal(err)
			}
			if ocr.calls.Load() != 2 {
				t.Errorf("OCR calls = %d, want 2 (one per page)", ocr.calls.Load())
			}
			if got := ocr.format.Load(); got != tc.format {
				t.Errorf("page image format = %v, want %s", got, tc.format)
			}
			if !strings.Contains(doc.RawText, "--- Page 2 ---") || !strings.Contains(doc.RawText, "Invoice 42") {
				t.Errorf("text = %q", doc.RawText)
			}
			if doc.Metadata["extractor"] != "pdf_ocr" || doc.Metadata["ocr_pages"] != "2" {
				t.Errorf("meta = %v", doc.Metadata)
			}
		})
	}
}

func TestPdfExtractor_ScannedPDFWithoutOCRIsAClearError(t *testing.T) {
	_, err := extractor.NewPdfExtractor().Extract(context.Background(), bytes.NewReader(fixture(t, "scanned.pdf")))
	if !errors.Is(err, extractor.ErrOCRUnavailable) {
		t.Fatalf("err = %v, want ErrOCRUnavailable", err)
	}
	// A vision extractor with no provider configured behaves the same.
	vision := extractor.NewImageVisionExtractor(extractor.ImageVisionConfig{QwenAPIKey: "", OpenAIAPIKey: ""})
	if vision.Configured() {
		t.Skip("a vision key is set in the environment")
	}
	_, err = extractor.NewPdfExtractorWithOCR(vision).Extract(context.Background(), bytes.NewReader(fixture(t, "scanned.pdf")))
	if !errors.Is(err, extractor.ErrOCRUnavailable) {
		t.Fatalf("err = %v, want ErrOCRUnavailable with an unconfigured vision provider", err)
	}
}
