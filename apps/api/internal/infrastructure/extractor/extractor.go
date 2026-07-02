package extractor

import (
	"context"
	"io"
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
