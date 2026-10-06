package extractor

import (
	"fmt"
	"strings"
)

// Tabular sources (CSV, Excel) are rendered as Markdown tables: readable on
// the item page, and they keep the header next to each value so a chunk cut
// from the middle of a sheet still says which column a number came from.
// Caps keep one huge export from becoming megabytes of near-identical rows —
// what matters for recall is the shape and a representative body.
const (
	maxTableRows      = 2000 // per sheet / file, excluding the header
	maxTableTotalRows = 5000 // across all sheets of a workbook
	maxTableCols      = 50
	maxCellChars      = 300
)

// tableWriter accumulates rows for one table and renders it.
type tableWriter struct {
	header  []string
	rows    [][]string
	width   int
	skipped int // non-empty rows dropped by the row cap
}

func cleanCell(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "|", "\\|")
	if r := []rune(s); len(r) > maxCellChars {
		s = string(r[:maxCellChars]) + "…"
	}
	return s
}

func rowIsEmpty(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// add appends a row, honouring the caps. limit is how many body rows this
// table may still hold. Returns false once the row was dropped by the cap.
func (t *tableWriter) add(row []string, limit int) bool {
	if rowIsEmpty(row) {
		return true
	}
	// Trim trailing empty cells so ragged rows don't widen the table.
	for len(row) > 0 && strings.TrimSpace(row[len(row)-1]) == "" {
		row = row[:len(row)-1]
	}
	if len(row) > maxTableCols {
		row = row[:maxTableCols]
	}
	cells := make([]string, len(row))
	for i, c := range row {
		cells[i] = cleanCell(c)
	}
	if t.header == nil {
		t.header = cells
		if len(cells) > t.width {
			t.width = len(cells)
		}
		return true
	}
	if len(t.rows) >= limit {
		t.skipped++
		return false
	}
	if len(cells) > t.width {
		t.width = len(cells)
	}
	t.rows = append(t.rows, cells)
	return true
}

func (t *tableWriter) render(sb *strings.Builder) {
	if t.header == nil {
		return
	}
	pad := func(r []string) []string {
		out := make([]string, t.width)
		copy(out, r)
		return out
	}
	header := pad(t.header)
	for i, h := range header {
		if h == "" {
			header[i] = fmt.Sprintf("Column %d", i+1)
		}
	}
	sb.WriteString("| " + strings.Join(header, " | ") + " |\n")
	sep := make([]string, t.width)
	for i := range sep {
		sep[i] = "---"
	}
	sb.WriteString("| " + strings.Join(sep, " | ") + " |\n")
	for _, r := range t.rows {
		sb.WriteString("| " + strings.Join(pad(r), " | ") + " |\n")
	}
	if t.skipped > 0 {
		fmt.Fprintf(sb, "\n(%d more rows not included — only the first %d rows are kept.)\n", t.skipped, len(t.rows))
	}
}

// textStats is the word/char count every extractor reports.
func textStats(s string) (words, chars int) {
	return len(strings.Fields(s)), len(s)
}
