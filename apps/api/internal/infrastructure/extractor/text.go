package extractor

import (
	"bufio"
	"context"
	"io"
	"strings"
)

// maxTextLine bounds one line of text: the upload size limit, 25 MiB, with room to spare.
const maxTextLine = 32 << 20

type TextExtractor struct{}

func NewTextExtractor() Extractor {
	return &TextExtractor{}
}

func (e *TextExtractor) Supports(mime string) bool {
	m := strings.ToLower(mime)
	return m == "text/plain" || m == "text/markdown" || m == "text/x-markdown"
}

func (e *TextExtractor) Extract(ctx context.Context, file io.Reader) (ExtractedDocument, error) {
	var builder strings.Builder
	scanner := bufio.NewScanner(file)
	// The default allows a line of 64 KB, so a pasted note or an export written as
	// one long paragraph failed with "token too long". A line may be as long as the
	// largest file an upload accepts.
	scanner.Buffer(make([]byte, 0, 64*1024), maxTextLine)

	wordCount := 0
	charCount := 0

	for scanner.Scan() {
		line := scanner.Text()
		builder.WriteString(line)
		builder.WriteString("\n")

		charCount += len(line)
		// Basic word count split logic
		words := strings.Fields(line)
		wordCount += len(words)
	}

	if err := scanner.Err(); err != nil {
		return ExtractedDocument{}, err
	}

	rawText := builder.String()

	return ExtractedDocument{
		RawText:        rawText,
		PageCount:      1,
		WordCount:      wordCount,
		CharacterCount: charCount,
		Language:       "en",
		Metadata: map[string]string{
			"format": "text",
		},
	}, nil
}
