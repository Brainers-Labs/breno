package extractor

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// PPTXExtractor pulls slide text and speaker notes out of a PowerPoint deck,
// slide by slide in presentation order.
type PPTXExtractor struct{}

func NewPPTXExtractor() Extractor { return &PPTXExtractor{} }

func (e *PPTXExtractor) Supports(mime string) bool {
	return mime == "application/vnd.openxmlformats-officedocument.presentationml.presentation"
}

const (
	nsDrawingML  = "http://schemas.openxmlformats.org/drawingml/2006/main"
	nsOfficeRels = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	relTypeSlide = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide"
	relTypeNotes = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/notesSlide"
	// maxOOXMLPart bounds how much of any one XML part is inflated.
	maxOOXMLPart = 32 << 20
)

var slideFileRe = regexp.MustCompile(`^ppt/slides/slide(\d+)\.xml$`)

type ooxmlRels struct {
	Rels []struct {
		ID     string `xml:"Id,attr"`
		Type   string `xml:"Type,attr"`
		Target string `xml:"Target,attr"`
	} `xml:"Relationship"`
}

func readZipPart(files map[string]*zip.File, name string) ([]byte, error) {
	f, ok := files[name]
	if !ok {
		return nil, fmt.Errorf("missing part %s", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, maxOOXMLPart+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxOOXMLPart {
		return nil, fmt.Errorf("part %s is too large", name)
	}
	return data, nil
}

// relsFor reads the relationships of an OOXML part (e.g. ppt/slides/slide1.xml
// → ppt/slides/_rels/slide1.xml.rels), resolving targets to zip paths.
func relsFor(files map[string]*zip.File, part string) map[string]struct{ Type, Target string } {
	out := map[string]struct{ Type, Target string }{}
	dir, base := path.Split(part)
	data, err := readZipPart(files, dir+"_rels/"+base+".rels")
	if err != nil {
		return out
	}
	var rels ooxmlRels
	if xml.Unmarshal(data, &rels) != nil {
		return out
	}
	for _, r := range rels.Rels {
		target := r.Target
		if strings.HasPrefix(target, "/") {
			target = strings.TrimPrefix(target, "/")
		} else {
			target = path.Clean(path.Join(dir, target))
		}
		out[r.ID] = struct{ Type, Target string }{r.Type, target}
	}
	return out
}

// slideOrder returns slide part paths in presentation order (from
// presentation.xml's sldIdLst), falling back to file-number order.
func slideOrder(files map[string]*zip.File) []string {
	if data, err := readZipPart(files, "ppt/presentation.xml"); err == nil {
		rels := relsFor(files, "ppt/presentation.xml")
		var order []string
		dec := xml.NewDecoder(bytes.NewReader(data))
		for {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "sldId" {
				for _, a := range se.Attr {
					if a.Name.Local == "id" && a.Name.Space == nsOfficeRels {
						if r, ok := rels[a.Value]; ok && r.Type == relTypeSlide {
							if _, exists := files[r.Target]; exists {
								order = append(order, r.Target)
							}
						}
					}
				}
			}
		}
		if len(order) > 0 {
			return order
		}
	}
	type numbered struct {
		n    int
		name string
	}
	var slides []numbered
	for name := range files {
		if m := slideFileRe.FindStringSubmatch(name); m != nil {
			n, _ := strconv.Atoi(m[1])
			slides = append(slides, numbered{n, name})
		}
	}
	sort.Slice(slides, func(i, j int) bool { return slides[i].n < slides[j].n })
	out := make([]string, len(slides))
	for i, s := range slides {
		out[i] = s.name
	}
	return out
}

// drawingMLParagraphs returns the text paragraphs (<a:p>) of a slide or notes
// part. Slide-number fields are skipped (notes pages carry one), as are
// paragraphs that end up empty.
func drawingMLParagraphs(data []byte) []string {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var paras []string
	var cur strings.Builder
	inText, skipField := false, 0
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Space != nsDrawingML {
				continue
			}
			switch t.Name.Local {
			case "p":
				cur.Reset()
			case "t":
				inText = true
			case "br":
				cur.WriteString(" ")
			case "fld":
				for _, a := range t.Attr {
					if a.Name.Local == "type" && a.Value == "slidenum" {
						skipField++
					}
				}
			}
		case xml.EndElement:
			if t.Name.Space != nsDrawingML {
				continue
			}
			switch t.Name.Local {
			case "t":
				inText = false
			case "fld":
				if skipField > 0 {
					skipField--
				}
			case "p":
				if s := strings.TrimSpace(cur.String()); s != "" {
					paras = append(paras, s)
				}
				cur.Reset()
			case "tab":
				cur.WriteString("\t")
			}
		case xml.CharData:
			if inText && skipField == 0 {
				cur.Write(t)
			}
		}
	}
	return paras
}

func (e *PPTXExtractor) Extract(ctx context.Context, file io.Reader) (ExtractedDocument, error) {
	buf, err := io.ReadAll(file)
	if err != nil {
		return ExtractedDocument{}, err
	}
	zr, err := zip.NewReader(bytes.NewReader(buf), int64(len(buf)))
	if err != nil {
		return ExtractedDocument{}, fmt.Errorf("could not open the PowerPoint file: %w", err)
	}
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[f.Name] = f
	}

	slides := slideOrder(files)
	if len(slides) == 0 {
		return ExtractedDocument{}, fmt.Errorf("the PowerPoint file has no slides")
	}

	var sb strings.Builder
	for i, slide := range slides {
		if err := ctx.Err(); err != nil {
			return ExtractedDocument{}, err
		}
		data, err := readZipPart(files, slide)
		if err != nil {
			continue
		}
		fmt.Fprintf(&sb, "## Slide %d\n\n", i+1)
		for _, p := range drawingMLParagraphs(data) {
			sb.WriteString(p)
			sb.WriteString("\n")
		}
		for _, r := range relsFor(files, slide) {
			if r.Type != relTypeNotes {
				continue
			}
			if notes, err := readZipPart(files, r.Target); err == nil {
				if paras := drawingMLParagraphs(notes); len(paras) > 0 {
					sb.WriteString("\nSpeaker notes:\n")
					for _, p := range paras {
						sb.WriteString(p)
						sb.WriteString("\n")
					}
				}
			}
			break
		}
		sb.WriteString("\n")
	}

	text := strings.TrimSpace(sb.String())
	words, chars := textStats(text)
	meta := map[string]string{
		"format": "pptx",
		"slides": fmt.Sprintf("%d", len(slides)),
	}
	if t := ooxmlCoreTitle(files); t != "" {
		meta["title"] = t
	}
	return ExtractedDocument{
		RawText:        text,
		PageCount:      len(slides),
		WordCount:      words,
		CharacterCount: chars,
		Language:       "en",
		Metadata:       meta,
	}, nil
}

// ooxmlCoreTitle reads dc:title from docProps/core.xml, if any.
func ooxmlCoreTitle(files map[string]*zip.File) string {
	data, err := readZipPart(files, "docProps/core.xml")
	if err != nil {
		return ""
	}
	var core struct {
		Title string `xml:"title"`
	}
	if xml.Unmarshal(data, &core) != nil {
		return ""
	}
	return strings.TrimSpace(core.Title)
}
