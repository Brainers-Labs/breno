// Package docgen renders a structured report as a real, openable .docx file.
// A .docx is just a zip archive of a few fixed XML parts (Office Open XML) —
// this writes them directly with the standard library rather than pulling in
// a generation dependency (most Go docx libraries are template-based, filling
// placeholders in an existing file, which doesn't fit "build one from
// arbitrary retrieved content"; the OOXML shape needed for headings and
// paragraphs is small enough to own directly).
package docgen

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
)

// Section is one heading + body pair in the generated report. Body may
// contain blank-line-separated paragraphs; each becomes its own <w:p>.
type Section struct {
	Heading string
	Body    string
}

const (
	contentTypesXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
</Types>`

	rootRelsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`

	documentRelsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
</Relationships>`
)

// GenerateReportDocx renders title + sections as a minimal, valid .docx.
// Formatting is direct run properties (bold/size), not named styles, so it
// renders identically in Word, LibreOffice, and Google Docs without needing
// an accompanying styles.xml part.
func GenerateReportDocx(title string, sections []Section) ([]byte, error) {
	var body strings.Builder

	body.WriteString(paragraph(title, 36, true, true))
	for _, s := range sections {
		if strings.TrimSpace(s.Heading) != "" {
			body.WriteString(paragraph(s.Heading, 26, true, false))
		}
		for _, p := range splitParagraphs(s.Body) {
			body.WriteString(paragraph(p, 22, false, false))
		}
	}

	documentXML := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
%s    <w:sectPr>
      <w:pgSz w:w="12240" w:h="15840"/>
      <w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/>
    </w:sectPr>
  </w:body>
</w:document>`, body.String())

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	files := []struct{ name, content string }{
		{"[Content_Types].xml", contentTypesXML},
		{"_rels/.rels", rootRelsXML},
		{"word/document.xml", documentXML},
		{"word/_rels/document.xml.rels", documentRelsXML},
	}
	for _, f := range files {
		w, err := zw.Create(f.name)
		if err != nil {
			return nil, fmt.Errorf("docgen: create %s: %w", f.name, err)
		}
		if _, err := w.Write([]byte(f.content)); err != nil {
			return nil, fmt.Errorf("docgen: write %s: %w", f.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("docgen: close archive: %w", err)
	}
	return buf.Bytes(), nil
}

// paragraph renders one <w:p> with a single run at the given half-point font
// size (Word's unit — 22 = 11pt body text, Word's own default).
func paragraph(text string, halfPointSize int, bold, center bool) string {
	rPr := fmt.Sprintf(`<w:sz w:val="%d"/><w:szCs w:val="%d"/>`, halfPointSize, halfPointSize)
	if bold {
		rPr = `<w:b/><w:bCs/>` + rPr
	}
	pPr := ""
	if center {
		pPr = `<w:pPr><w:jc w:val="center"/></w:pPr>`
	}
	return fmt.Sprintf("    <w:p>%s<w:r><w:rPr>%s</w:rPr><w:t xml:space=\"preserve\">%s</w:t></w:r></w:p>\n", pPr, rPr, escapeXML(text))
}

// splitParagraphs breaks a body on blank lines so each becomes its own <w:p>
// (a Word paragraph doesn't wrap embedded newlines the way plain text does).
func splitParagraphs(body string) []string {
	raw := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n\n")
	var out []string
	for _, p := range raw {
		p = strings.TrimSpace(strings.ReplaceAll(p, "\n", " "))
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		out = append(out, "")
	}
	return out
}

func escapeXML(s string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return replacer.Replace(s)
}
