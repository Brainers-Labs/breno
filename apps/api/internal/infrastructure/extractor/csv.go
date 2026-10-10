package extractor

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
)

// CSVExtractor renders a CSV (or semicolon/tab separated) file as a Markdown
// table, capped at maxTableRows body rows.
type CSVExtractor struct{}

func NewCSVExtractor() Extractor { return &CSVExtractor{} }

func (e *CSVExtractor) Supports(mime string) bool {
	return strings.ToLower(mime) == "text/csv"
}

// sniffDelimiter picks the separator that occurs most in the first line —
// European Excel exports use ';', database dumps often use tabs.
func sniffDelimiter(data []byte) rune {
	line := data
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		line = data[:i]
	}
	best, bestN := ',', bytes.Count(line, []byte{','})
	for _, d := range []rune{';', '\t', '|'} {
		if n := bytes.Count(line, []byte(string(d))); n > bestN {
			best, bestN = d, n
		}
	}
	return best
}

func (e *CSVExtractor) Extract(ctx context.Context, file io.Reader) (ExtractedDocument, error) {
	data, err := io.ReadAll(file)
	if err != nil {
		return ExtractedDocument{}, fmt.Errorf("read csv: %w", err)
	}
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF")) // UTF-8 BOM from Excel

	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = sniffDelimiter(data)
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	r.ReuseRecord = false

	var t tableWriter
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			// A malformed line mid-file shouldn't lose everything before it.
			var pe *csv.ParseError
			if errors.As(err, &pe) {
				continue
			}
			return ExtractedDocument{}, fmt.Errorf("parse csv: %w", err)
		}
		t.add(rec, maxTableRows)
	}
	if t.header == nil {
		return ExtractedDocument{}, fmt.Errorf("the CSV file has no rows")
	}

	var sb strings.Builder
	t.render(&sb)
	text := sb.String()
	words, chars := textStats(text)
	return ExtractedDocument{
		RawText:        text,
		PageCount:      1,
		WordCount:      words,
		CharacterCount: chars,
		Language:       "en",
		Metadata: map[string]string{
			"format":    "csv",
			"rows":      fmt.Sprintf("%d", len(t.rows)+t.skipped),
			"truncated": fmt.Sprintf("%t", t.skipped > 0),
		},
	}, nil
}
