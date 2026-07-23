package extractor

import (
	"context"
	"io"
	"strings"
	"unicode/utf8"
)

type ExtractedDocument struct {
	RawText        string
	PageCount      int
	WordCount      int
	CharacterCount int
	Language       string
	Metadata       map[string]string
}

type Extractor interface {
	Supports(mime string) bool
	Extract(ctx context.Context, file io.Reader) (ExtractedDocument, error)
}

// SanitizeText strips NUL bytes and repairs invalid UTF-8 byte sequences in
// extracted text. Some PDFs (broken embedded fonts, non-standard CID/Type3
// encodings without a usable ToUnicode CMap) make rsc.io/pdf's glyph-to-text
// mapping emit byte sequences that are not valid UTF-8. Postgres rejects
// those outright on insert ("invalid byte sequence for encoding \"UTF8\""),
// which previously surfaced to the user as a confusing upload rejection
// instead of the file ingesting with whatever text could actually be
// recovered. Called once at the ingestion boundary rather than inside each
// extractor, so every format (pdf, docx, txt) is covered the same way.
func SanitizeText(s string) string {
	s = strings.ReplaceAll(s, "\x00", "")
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	return s
}
