// Package docgen renders a structured report as a real, openable .docx file.
// A .docx is just a zip archive of a handful of fixed XML parts (Office Open
// XML) — this writes them directly with the standard library rather than
// pulling in a generation dependency (most Go docx libraries are template-
// based, filling placeholders in an existing file, which doesn't fit "build
// one from arbitrary retrieved content"; the OOXML shape needed for a real
// styled report — named styles, metadata, headers/footers, lists, tables —
// is well within reach to own directly and worth it for the control it
// gives over exactly how an Breno report looks).
package docgen

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"time"
)

// Section is one heading + body pair in the generated report. Body may
// contain blank-line-separated paragraphs, "- "/"* " bullet lines, "1. "
// numbered lines, or a "| a | b |" markdown table — each renders as real
// Word structure, not flattened text (see docx_blocks.go).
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
  <Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>
  <Override PartName="/word/numbering.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.numbering+xml"/>
  <Override PartName="/word/header1.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.header+xml"/>
  <Override PartName="/word/footer1.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"/>
  <Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>
  <Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/>
</Types>`

	rootRelsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>
  <Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties" Target="docProps/app.xml"/>
</Relationships>`

	documentRelsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/header" Target="header1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer1.xml"/>
  <Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
  <Relationship Id="rId4" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/numbering" Target="numbering.xml"/>
</Relationships>`
)

// GenerateReportDocx renders title + sections as a fully styled .docx: named
// styles (Title/Heading1/ListParagraph/...), document metadata (title,
// author "Breno"), a branded header/footer with live page-number fields, and
// real lists/tables parsed out of each section's body — not direct bold/size
// formatting on flat paragraphs.
func GenerateReportDocx(title string, sections []Section) ([]byte, error) {
	now := time.Now()

	var body strings.Builder
	body.WriteString(titleBlockXML(title, now))
	for _, s := range sections {
		if strings.TrimSpace(s.Heading) != "" {
			body.WriteString(headingXML(s.Heading))
		}
		for _, b := range parseBlocks(s.Body) {
			body.WriteString(renderBlock(b))
		}
	}

	documentXML := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <w:body>
%s    <w:sectPr>
      <w:headerReference w:type="default" r:id="rId1"/>
      <w:footerReference w:type="default" r:id="rId2"/>
      <w:pgSz w:w="12240" w:h="15840"/>
      <w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="720" w:footer="720"/>
    </w:sectPr>
  </w:body>
</w:document>`, body.String())

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	files := []struct{ name, content string }{
		{"[Content_Types].xml", contentTypesXML},
		{"_rels/.rels", rootRelsXML},
		{"docProps/core.xml", coreXML(title, "Breno", now)},
		{"docProps/app.xml", appPropsXML},
		{"word/document.xml", documentXML},
		{"word/_rels/document.xml.rels", documentRelsXML},
		{"word/styles.xml", stylesXML},
		{"word/numbering.xml", numberingXML},
		{"word/header1.xml", headerXML},
		{"word/footer1.xml", footerXML},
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

func titleBlockXML(title string, generated time.Time) string {
	var b strings.Builder
	b.WriteString("    <w:p><w:pPr><w:pStyle w:val=\"Title\"/></w:pPr><w:r><w:t xml:space=\"preserve\">")
	b.WriteString(escapeXML(title))
	b.WriteString("</w:t></w:r></w:p>\n")
	b.WriteString("    <w:p><w:pPr><w:pStyle w:val=\"Subtitle\"/></w:pPr><w:r><w:t xml:space=\"preserve\">Generated by Breno on ")
	b.WriteString(escapeXML(generated.Format("January 2, 2006")))
	b.WriteString("</w:t></w:r></w:p>\n")
	return b.String()
}

func headingXML(text string) string {
	return "    <w:p><w:pPr><w:pStyle w:val=\"Heading1\"/></w:pPr><w:r><w:t xml:space=\"preserve\">" +
		escapeXML(text) + "</w:t></w:r></w:p>\n"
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
