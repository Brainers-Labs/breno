package extractor

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"

	rscpdf "company-brain/api/internal/infrastructure/extractor/pdfparser"
)

type PdfExtractor struct{}

func NewPdfExtractor() Extractor {
	return &PdfExtractor{}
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
		for _, text := range content.Text {
			textBuilder.WriteString(text.S)
			textBuilder.WriteString(" ")
			charCount += len(text.S)
			wordCount += len(strings.Fields(text.S))
		}
	}

	rawText := strings.TrimSpace(textBuilder.String())

	// Extract document-level metadata from PDF Trailer dict
	meta := map[string]string{
		"format": "pdf",
		"pages":  fmt.Sprintf("%d", numPages),
	}
	trailerInfo := reader.Trailer().Key("Info")
	if !trailerInfo.IsNull() {
		if title := trailerInfo.Key("Title"); !title.IsNull() {
			meta["title"] = title.String()
		}
		if author := trailerInfo.Key("Author"); !author.IsNull() {
			meta["author"] = author.String()
		}
		if created := trailerInfo.Key("CreationDate"); !created.IsNull() {
			meta["created_at"] = created.String()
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
