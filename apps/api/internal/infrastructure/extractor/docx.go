package extractor

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"regexp"
	"strings"
)

type DocxExtractor struct{}

func NewDocxExtractor() Extractor {
	return &DocxExtractor{}
}

func (e *DocxExtractor) Supports(mime string) bool {
	return mime == "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
}

func (e *DocxExtractor) Extract(ctx context.Context, file io.Reader) (ExtractedDocument, error) {
	// Read full stream into buffer to support archive/zip ReaderAt seek requirements
	buf, err := io.ReadAll(file)
	if err != nil {
		return ExtractedDocument{}, err
	}

	zipReader, err := zip.NewReader(bytes.NewReader(buf), int64(len(buf)))
	if err != nil {
		return ExtractedDocument{}, err
	}

	// 1. Locate word/document.xml inside openxml zip file
	var docXMLFile *zip.File
	for _, f := range zipReader.File {
		if f.Name == "word/document.xml" {
			docXMLFile = f
			break
		}
	}

	if docXMLFile == nil {
		// Fallback for empty/unrecognized docx structures
		return ExtractedDocument{Language: "en", Metadata: map[string]string{"format": "docx"}}, nil
	}

	rc, err := docXMLFile.Open()
	if err != nil {
		return ExtractedDocument{}, err
	}
	defer rc.Close()

	xmlContent, err := io.ReadAll(rc)
	if err != nil {
		return ExtractedDocument{}, err
	}

	// 2. Parse text runs tags `<w:t>text content</w:t>` inside docx XML using a clean regex
	re := regexp.MustCompile(`<w:t[^>]*>([^<]*)</w:t>`)
	matches := re.FindAllSubmatch(xmlContent, -1)

	var textBuilder strings.Builder
	wordCount := 0
	charCount := 0

	for _, match := range matches {
		if len(match) > 1 {
			paragraph := string(match[1])
			textBuilder.WriteString(paragraph)
			textBuilder.WriteString(" ")
			
			charCount += len(paragraph)
			wordCount += len(strings.Fields(paragraph))
		}
	}

	rawText := textBuilder.String()

	return ExtractedDocument{
		RawText:        rawText,
		PageCount:      1,
		WordCount:      wordCount,
		CharacterCount: charCount,
		Language:       "en",
		Metadata: map[string]string{
			"format": "docx",
		},
	}, nil
}
