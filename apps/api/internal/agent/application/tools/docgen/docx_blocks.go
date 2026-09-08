package docgen

import (
	"regexp"
	"strconv"
	"strings"
)

// A block is one renderable unit inside a section body: a plain paragraph,
// one bullet/numbered list item, or a whole table. The LLM drafting a report
// naturally writes markdown-ish structure (blank-line paragraphs, "- item"
// bullets, "1. item" numbered steps, "| a | b |" tables) — parsing that into
// real Word paragraphs/lists/tables is what makes the output look like an
// authored report instead of one run-on blob of text per section.
type blockKind int

const (
	blockParagraph blockKind = iota
	blockBullet
	blockNumbered
	blockTable
)

type block struct {
	kind blockKind
	text string     // paragraph / bullet / numbered
	rows [][]string // table only; rows[0] is the header row
}

var (
	bulletLineRe   = regexp.MustCompile(`^[-*\x{2022}]\s+(.*)$`)
	numberedLineRe = regexp.MustCompile(`^\d+[.)]\s+(.*)$`)
	tableRowRe     = regexp.MustCompile(`^\|.*\|$`)
	tableSepRe     = regexp.MustCompile(`^\|?[\s:|-]+\|?$`)
)

// parseBlocks splits a section body into blocks. Groups are separated by
// blank lines; within a group, a run of table rows, all-bullet lines, or
// all-numbered lines is recognized as that kind, otherwise the group is one
// plain paragraph (its lines joined with spaces).
func parseBlocks(body string) []block {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	groups := strings.Split(body, "\n\n")

	var blocks []block
	for _, g := range groups {
		lines := nonEmptyLines(g)
		if len(lines) == 0 {
			continue
		}

		if isMarkdownTable(lines) {
			blocks = append(blocks, block{kind: blockTable, rows: parseMarkdownTable(lines)})
			continue
		}
		if kind, items, ok := listBlock(lines); ok {
			for _, item := range items {
				blocks = append(blocks, block{kind: kind, text: item})
			}
			continue
		}
		blocks = append(blocks, block{kind: blockParagraph, text: strings.Join(lines, " ")})
	}
	if len(blocks) == 0 {
		blocks = append(blocks, block{kind: blockParagraph, text: ""})
	}
	return blocks
}

func nonEmptyLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// listBlock reports whether every line in the group is a bullet (or every
// line is numbered), returning the item text with its marker stripped.
// Mixed groups (some bulleted, some not) are treated as plain paragraphs
// instead — a partial match is more likely mis-detection than intent.
func listBlock(lines []string) (blockKind, []string, bool) {
	bulletItems := make([]string, 0, len(lines))
	allBullets := true
	for _, l := range lines {
		m := bulletLineRe.FindStringSubmatch(l)
		if m == nil {
			allBullets = false
			break
		}
		bulletItems = append(bulletItems, m[1])
	}
	if allBullets {
		return blockBullet, bulletItems, true
	}

	numberedItems := make([]string, 0, len(lines))
	allNumbered := true
	for _, l := range lines {
		m := numberedLineRe.FindStringSubmatch(l)
		if m == nil {
			allNumbered = false
			break
		}
		numberedItems = append(numberedItems, m[1])
	}
	if allNumbered {
		return blockNumbered, numberedItems, true
	}
	return 0, nil, false
}

// isMarkdownTable requires at least a header row and a separator row
// ("|---|---|"-style) — this is deliberately strict so an ordinary sentence
// that happens to contain a "|" character is never misread as a table.
func isMarkdownTable(lines []string) bool {
	if len(lines) < 2 {
		return false
	}
	if !tableRowRe.MatchString(lines[0]) {
		return false
	}
	return tableSepRe.MatchString(lines[1])
}

func parseMarkdownTable(lines []string) [][]string {
	var rows [][]string
	for i, l := range lines {
		if i == 1 {
			continue // the |---|---| separator row carries no data
		}
		cells := strings.Split(strings.Trim(l, "|"), "|")
		for j := range cells {
			cells[j] = strings.TrimSpace(cells[j])
		}
		rows = append(rows, cells)
	}
	return rows
}

// renderBlock turns one block into its Word XML. bullets/numbers reference
// the ListParagraph style + the matching numbering.xml list (numId 1 or 2);
// tables become a real <w:tbl>, not a paragraph with pipe characters in it.
func renderBlock(b block) string {
	switch b.kind {
	case blockBullet:
		return listItemXML(b.text, 1)
	case blockNumbered:
		return listItemXML(b.text, 2)
	case blockTable:
		return tableXML(b.rows)
	default:
		return bodyParagraphXML(b.text)
	}
}

func bodyParagraphXML(text string) string {
	return "    <w:p><w:r><w:t xml:space=\"preserve\">" + escapeXML(text) + "</w:t></w:r></w:p>\n"
}

func listItemXML(text string, numID int) string {
	return "    <w:p><w:pPr><w:pStyle w:val=\"ListParagraph\"/><w:numPr><w:ilvl w:val=\"0\"/><w:numId w:val=\"" +
		strconv.Itoa(numID) + "\"/></w:numPr></w:pPr><w:r><w:t xml:space=\"preserve\">" + escapeXML(text) + "</w:t></w:r></w:p>\n"
}

func tableXML(rows [][]string) string {
	if len(rows) == 0 {
		return ""
	}
	cols := 0
	for _, r := range rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	var b strings.Builder
	b.WriteString("    <w:tbl><w:tblPr><w:tblW w:w=\"0\" w:type=\"auto\"/><w:tblBorders>")
	for _, edge := range []string{"top", "left", "bottom", "right", "insideH", "insideV"} {
		b.WriteString("<w:" + edge + " w:val=\"single\" w:sz=\"4\" w:color=\"" + brenoTableRule + "\"/>")
	}
	b.WriteString("</w:tblBorders></w:tblPr><w:tblGrid>")
	for i := 0; i < cols; i++ {
		b.WriteString("<w:gridCol/>")
	}
	b.WriteString("</w:tblGrid>\n")

	for rowIdx, row := range rows {
		b.WriteString("      <w:tr>")
		for i := 0; i < cols; i++ {
			cell := ""
			if i < len(row) {
				cell = row[i]
			}
			shading := ""
			runProps := ""
			if rowIdx == 0 {
				shading = "<w:shd w:val=\"clear\" w:fill=\"" + brenoTableFill + "\"/>"
				runProps = "<w:b/><w:bCs/>"
			}
			b.WriteString("<w:tc><w:tcPr>" + shading + "</w:tcPr><w:p><w:r><w:rPr>" + runProps + "</w:rPr><w:t xml:space=\"preserve\">" +
				escapeXML(cell) + "</w:t></w:r></w:p></w:tc>")
		}
		b.WriteString("</w:tr>\n")
	}
	b.WriteString("    </w:tbl>\n")
	return b.String()
}
