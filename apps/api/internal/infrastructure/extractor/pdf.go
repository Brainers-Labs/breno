package extractor

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"strings"

	rscpdf "company-brain/api/internal/infrastructure/extractor/pdfparser"
)

type PdfExtractor struct {
	// ocr reads scanned pages when the PDF has no text layer; nil means the
	// fallback isn't configured.
	ocr PageOCR
}

func NewPdfExtractor() Extractor {
	return &PdfExtractor{}
}

// NewPdfExtractorWithOCR enables the scanned-PDF fallback: when text
// extraction yields almost nothing, each page's image is read by ocr.
func NewPdfExtractorWithOCR(ocr PageOCR) Extractor {
	return &PdfExtractor{ocr: ocr}
}

func (e *PdfExtractor) Supports(mime string) bool {
	return mime == "application/pdf"
}

func (e *PdfExtractor) Extract(ctx context.Context, file io.Reader) (doc ExtractedDocument, err error) {
	// The underlying parser (a local fork of rsc.io/pdf — see ./pdfparser)
	// panics (rather than returning an error) on several classes of
	// malformed input — confirmed in production, where an uploaded PDF
	// panicked mid-page-scan ("malformed PDF: reading at offset 0: stream
	// not present") and crashed the whole server. Recover here so a bad
	// PDF degrades to a normal returned error instead of an unhandled panic.
	defer func() {
		if r := recover(); r != nil {
			doc = ExtractedDocument{}
			err = fmt.Errorf("could not parse PDF: %v", r)
		}
	}()

	// rsc.io/pdf requires an io.ReaderAt, so we must buffer the stream
	buf, err := io.ReadAll(file)
	if err != nil {
		return ExtractedDocument{}, fmt.Errorf("failed to buffer PDF stream: %w", err)
	}

	reader, err := rscpdf.NewReader(bytes.NewReader(buf), int64(len(buf)))
	if err != nil {
		return ExtractedDocument{}, fmt.Errorf("failed to open PDF for parsing: %w", err)
	}

	numPages := reader.NumPage()
	var textBuilder strings.Builder
	wordCount := 0
	charCount := 0

	for i := 1; i <= numPages; i++ {
		page := reader.Page(i)
		if page.V.IsNull() {
			continue
		}
		content := page.Content()
		writeGlyphRuns(&textBuilder, content.Text)
		textBuilder.WriteString("\n\n")
	}

	rawText := strings.TrimSpace(textBuilder.String())
	wordCount, charCount = textStats(rawText)

	// Extract document-level metadata from PDF Trailer dict
	meta := map[string]string{
		"format": "pdf",
		"pages":  fmt.Sprintf("%d", numPages),
	}
	trailerInfo := reader.Trailer().Key("Info")
	if !trailerInfo.IsNull() {
		if title := trailerInfo.Key("Title"); !title.IsNull() {
			meta["title"] = title.Text()
		}
		if author := trailerInfo.Key("Author"); !author.IsNull() {
			meta["author"] = author.Text()
		}
		if created := trailerInfo.Key("CreationDate"); !created.IsNull() {
			meta["created_at"] = created.Text()
		}
	}

	if needsOCR(rawText, numPages) {
		ocrText, ocrMeta, err := e.ocrFallback(ctx, reader)
		switch {
		case err == nil && ocrText != "":
			rawText = ocrText
			wordCount, charCount = textStats(ocrText)
			for k, v := range ocrMeta {
				meta[k] = v
			}
		case strings.TrimSpace(rawText) != "":
			// Some text beats none: keep what the text layer had rather than
			// refusing a PDF that is merely sparse.
		case err != nil:
			return ExtractedDocument{}, err
		default:
			return ExtractedDocument{}, fmt.Errorf("this PDF has no text layer and no page images that could be read")
		}
	}

	return ExtractedDocument{
		RawText:        rawText,
		PageCount:      numPages,
		WordCount:      wordCount,
		CharacterCount: charCount,
		Language:       "en",
		Metadata:       meta,
	}, nil
}

// ocrFallback renders the pages to images and reads them with the OCR
// provider. Returns ErrOCRUnavailable (wrapped) when none is configured.
func (e *PdfExtractor) ocrFallback(ctx context.Context, reader *rscpdf.Reader) (string, map[string]string, error) {
	if e.ocr == nil {
		return "", nil, ErrOCRUnavailable
	}
	imgs, skipped, imgErr := collectPageImages(reader)
	if len(imgs) == 0 {
		if imgErr != nil {
			return "", nil, fmt.Errorf("this PDF has no text layer and its page images couldn't be decoded: %w", imgErr)
		}
		return "", nil, fmt.Errorf("this PDF has no text layer and no page images that could be read")
	}
	text, read, err := ocrPages(ctx, e.ocr, imgs)
	if err != nil {
		return "", nil, err
	}
	return text, map[string]string{
		"extractor":          "pdf_ocr",
		"ocr_pages":          fmt.Sprintf("%d", read),
		"ocr_pages_not_read": fmt.Sprintf("%d", skipped),
	}, nil
}

// writeGlyphRuns joins the parser's text runs (often one glyph each) by
// position: a run continuing on the same baseline right after the previous
// one is appended directly, a horizontal gap becomes a space and a change
// of baseline a newline. Writing a space after every run turned
// per-glyph PDFs into "F o r k l i f t".
func writeGlyphRuns(sb *strings.Builder, runs []rscpdf.Text) {
	for i, t := range runs {
		if i > 0 {
			prev := runs[i-1]
			size := t.FontSize
			if size <= 0 {
				size = 10
			}
			switch {
			case math.Abs(t.Y-prev.Y) > size*0.5:
				sb.WriteString("\n")
			case t.X-(prev.X+prev.W) > size*0.15 || t.X < prev.X:
				if !strings.HasSuffix(prev.S, " ") && !strings.HasPrefix(t.S, " ") {
					sb.WriteString(" ")
				}
			}
		}
		sb.WriteString(t.S)
	}
}
