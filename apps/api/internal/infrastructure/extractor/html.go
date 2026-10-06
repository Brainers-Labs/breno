package extractor

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"

	readability "github.com/go-shiori/go-readability"
	"golang.org/x/net/html"
)

// HTMLExtractor turns an HTML file into readable text. Readability is tried
// first (it drops navigation, footers and scripts from saved web pages); a
// block-aware text walk is the fallback for documents that aren't articles —
// exported wiki pages, reports with tables — where readability would throw
// away most of the content.
type HTMLExtractor struct{}

func NewHTMLExtractor() Extractor { return &HTMLExtractor{} }

func (e *HTMLExtractor) Supports(mime string) bool {
	m := strings.ToLower(mime)
	return m == "text/html" || m == "application/xhtml+xml"
}

func (e *HTMLExtractor) Extract(ctx context.Context, file io.Reader) (ExtractedDocument, error) {
	data, err := io.ReadAll(file)
	if err != nil {
		return ExtractedDocument{}, fmt.Errorf("read html: %w", err)
	}
	text, title := ReadableHTML(data)
	if strings.TrimSpace(text) == "" {
		return ExtractedDocument{}, fmt.Errorf("the HTML file has no readable text")
	}
	words, chars := textStats(text)
	meta := map[string]string{"format": "html"}
	if title != "" {
		meta["title"] = title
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

// ReadableHTML returns the readable text and title of an HTML document.
func ReadableHTML(data []byte) (text, title string) {
	plain, plainTitle := htmlVisibleText(data)
	base, _ := url.Parse("http://localhost/")
	if art, err := readability.FromReader(bytes.NewReader(data), base); err == nil {
		rt := strings.TrimSpace(art.TextContent)
		// Prefer readability only when it kept most of the document; on
		// non-article pages it can return a single paragraph.
		if rt != "" && len(rt)*10 >= len(plain)*4 {
			title = strings.TrimSpace(art.Title)
			if title == "" {
				title = plainTitle
			}
			return collapseBlankLines(rt), title
		}
	}
	return plain, plainTitle
}

var blockTags = map[string]bool{
	"p": true, "div": true, "br": true, "li": true, "tr": true, "h1": true, "h2": true,
	"h3": true, "h4": true, "h5": true, "h6": true, "section": true, "article": true,
	"header": true, "footer": true, "blockquote": true, "pre": true, "table": true,
	"ul": true, "ol": true, "dd": true, "dt": true, "hr": true, "figcaption": true,
}

var skipTags = map[string]bool{
	"script": true, "style": true, "noscript": true, "template": true, "svg": true, "head": true,
}

// htmlVisibleText walks the document and keeps visible text, with newlines
// at block boundaries and " | " between table cells.
func htmlVisibleText(data []byte) (string, string) {
	z := html.NewTokenizer(bytes.NewReader(data))
	var sb strings.Builder
	var title strings.Builder
	skip, inTitle := 0, false
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			return collapseBlankLines(sb.String()), strings.TrimSpace(title.String())
		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := z.TagName()
			tag := string(name)
			if tag == "title" {
				inTitle = tt == html.StartTagToken
				continue
			}
			if skipTags[tag] && tt == html.StartTagToken {
				skip++
				continue
			}
			if blockTags[tag] {
				sb.WriteString("\n")
			} else if tag == "td" || tag == "th" {
				sb.WriteString(" | ")
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			tag := string(name)
			if tag == "title" {
				inTitle = false
				continue
			}
			if skipTags[tag] && skip > 0 {
				skip--
				continue
			}
			if blockTags[tag] {
				sb.WriteString("\n")
			}
		case html.TextToken:
			if inTitle {
				title.Write(z.Text())
				continue
			}
			if skip > 0 {
				continue
			}
			t := strings.Join(strings.Fields(string(z.Text())), " ")
			if t != "" {
				sb.WriteString(t)
				sb.WriteString(" ")
			}
		}
	}
}

var multiBlank = regexp.MustCompile(`\n[ \t]*(\n[ \t]*)+`)

func collapseBlankLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	s = strings.Join(lines, "\n")
	return strings.TrimSpace(multiBlank.ReplaceAllString(s, "\n\n"))
}
