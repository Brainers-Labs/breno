package extractor

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"
)

// XLSXExtractor renders each worksheet of an Excel workbook as a titled
// Markdown table, using the cell values as Excel displays them (formatted
// numbers and dates, formula results).
type XLSXExtractor struct{}

func NewXLSXExtractor() Extractor { return &XLSXExtractor{} }

func (e *XLSXExtractor) Supports(mime string) bool {
	return mime == "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
}

// A workbook is attacker-controlled ZIP input; bound what excelize will
// inflate so a zip bomb can't exhaust memory.
const (
	xlsxUnzipLimit    = 256 << 20
	xlsxUnzipXMLLimit = 64 << 20
)

func (e *XLSXExtractor) Extract(ctx context.Context, file io.Reader) (ExtractedDocument, error) {
	f, err := excelize.OpenReader(file, excelize.Options{UnzipSizeLimit: xlsxUnzipLimit, UnzipXMLSizeLimit: xlsxUnzipXMLLimit})
	if err != nil {
		return ExtractedDocument{}, fmt.Errorf("could not open the Excel workbook: %w", err)
	}
	defer f.Close()

	var sb strings.Builder
	sheets := f.GetSheetList()
	remaining := maxTableTotalRows
	totalRows, kept := 0, 0
	truncated := false
	for _, name := range sheets {
		if err := ctx.Err(); err != nil {
			return ExtractedDocument{}, err
		}
		if visible, err := f.GetSheetVisible(name); err == nil && !visible {
			continue // hidden helper sheets are lookup tables, not content
		}
		rows, err := f.Rows(name)
		if err != nil {
			continue
		}
		var t tableWriter
		limit := min(maxTableRows, remaining)
		for rows.Next() {
			cols, err := rows.Columns()
			if err != nil {
				break
			}
			t.add(cols, limit)
		}
		_ = rows.Close()
		if t.header == nil {
			continue
		}
		fmt.Fprintf(&sb, "## Sheet: %s\n\n", name)
		t.render(&sb)
		sb.WriteString("\n")
		remaining -= len(t.rows)
		kept += len(t.rows)
		totalRows += len(t.rows) + t.skipped
		if t.skipped > 0 {
			truncated = true
		}
	}

	text := strings.TrimSpace(sb.String())
	if text == "" {
		return ExtractedDocument{}, fmt.Errorf("the Excel workbook has no visible cells with content")
	}
	words, chars := textStats(text)
	meta := map[string]string{
		"format":    "xlsx",
		"sheets":    fmt.Sprintf("%d", len(sheets)),
		"rows":      fmt.Sprintf("%d", totalRows),
		"truncated": fmt.Sprintf("%t", truncated),
	}
	if props, err := f.GetDocProps(); err == nil && props != nil && strings.TrimSpace(props.Title) != "" {
		meta["title"] = strings.TrimSpace(props.Title)
	}
	return ExtractedDocument{
		RawText:        text,
		PageCount:      1,
		WordCount:      words,
		CharacterCount: chars,
		Language:       "en",
		Metadata:       meta,
	}, nil
}
