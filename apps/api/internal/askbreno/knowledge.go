// Package askbreno answers questions about Breno itself, for the "Ask Breno"
// chat on the website, the documentation, the app and the admin portal.
//
// It knows only what is written down: a hand-written brief (always in the
// prompt) plus the published documentation (the best-matching passages are added
// per question). It has no access to anyone's workspace, no tools, and decides
// nothing about access, so a prompt that tries to steer it can at most make it
// say something about public documentation.
package askbreno

import (
	"embed"
	"math"
	"path"
	"sort"
	"strings"
	"unicode"
)

//go:embed knowledge/*.md knowledge/docs/*.md knowledge/admin/*.md
var files embed.FS

// Audience is who is asking. Public knowledge is the brief and the documentation;
// the admin audience adds the internal portal's own guide, and is only ever used
// behind an administrator's session.
type Audience string

const (
	Public Audience = "public"
	Admin  Audience = "admin"
)

type chunk struct {
	title  string // "Page title: Section"
	url    string // where to read more
	page   string // page title, for the sources list
	text   string
	terms  map[string]int
	length int
}

// Knowledge is the searchable body of documentation.
type Knowledge struct {
	chunks []chunk
	df     map[string]int
	avgLen float64
	brief  string
	extra  string // admin-only brief
}

var stop = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an and are as at be by can do does for from has have how i in is it its my of on or so that the their there this to was we what when where which who will with you your me about into not but if then than also just use using get`) {
		stop[w] = true
	}
}

// tokens lowercases, splits on anything that is not a letter or digit, drops
// filler words, and folds a plural to its singular so "tokens" finds "token".
func tokens(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len(w) < 2 || stop[w] {
			continue
		}
		if len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = w[:len(w)-1]
		}
		out = append(out, w)
	}
	return out
}

// frontmatter splits "---\nk: v\n---\nbody" and returns the values and body.
func frontmatter(src string) (map[string]string, string) {
	meta := map[string]string{}
	if !strings.HasPrefix(src, "---\n") {
		return meta, src
	}
	end := strings.Index(src[4:], "\n---\n")
	if end < 0 {
		return meta, src
	}
	for _, line := range strings.Split(src[4:4+end], "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok {
			meta[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return meta, src[4+end+5:]
}

const maxChunk = 1800

// split cuts a page at its "## " headings, and cuts any section longer than
// maxChunk at a paragraph boundary.
func split(body string) (heads []string, texts []string) {
	cur := ""
	head := ""
	flush := func() {
		t := strings.TrimSpace(cur)
		if t == "" {
			cur = ""
			return
		}
		for len(t) > maxChunk {
			cut := strings.LastIndex(t[:maxChunk], "\n\n")
			if cut < 200 {
				cut = maxChunk
			}
			heads, texts = append(heads, head), append(texts, strings.TrimSpace(t[:cut]))
			t = strings.TrimSpace(t[cut:])
		}
		heads, texts = append(heads, head), append(texts, t)
		cur = ""
	}
	inFence := false
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "```") {
			inFence = !inFence
		}
		if !inFence && strings.HasPrefix(line, "## ") {
			flush()
			head = strings.TrimSpace(line[3:])
		}
		cur += line + "\n"
	}
	flush()
	return
}

// Load reads the embedded knowledge.
func Load() (*Knowledge, error) {
	k := &Knowledge{df: map[string]int{}}
	add := func(page, url, head, text string) {
		title := page
		if head != "" && head != page {
			title = page + ": " + head
		}
		c := chunk{title: title, url: url, page: page, text: text, terms: map[string]int{}}
		// the title counts double: a question that names the page should find it
		for _, t := range tokens(title + " " + title + " " + text) {
			c.terms[t]++
			c.length++
		}
		k.chunks = append(k.chunks, c)
	}
	read := func(dir string) error {
		entries, err := files.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			raw, err := files.ReadFile(path.Join(dir, e.Name()))
			if err != nil {
				return err
			}
			meta, body := frontmatter(string(raw))
			title := meta["title"]
			if title == "" {
				title = strings.TrimSuffix(e.Name(), ".md")
			}
			if dir == "knowledge" {
				k.brief = strings.TrimSpace(body)
				continue
			}
			url := meta["url"]
			if dir == "knowledge/docs" {
				section, name, ok := strings.Cut(strings.TrimSuffix(e.Name(), ".md"), "__")
				if !ok {
					continue
				}
				url = "/docs/" + section + "/" + name
			}
			heads, texts := split(body)
			for i := range texts {
				add(title, url, heads[i], texts[i])
			}
		}
		return nil
	}
	if err := read("knowledge"); err != nil {
		return nil, err
	}
	if err := read("knowledge/docs"); err != nil {
		return nil, err
	}
	// the admin guide is one short page: it is the admin brief, always in for that audience
	if raw, err := files.ReadFile("knowledge/admin/01-admin-portal.md"); err == nil {
		_, body := frontmatter(string(raw))
		k.extra = strings.TrimSpace(body)
	}
	total := 0
	for _, c := range k.chunks {
		for t := range c.terms {
			k.df[t]++
		}
		total += c.length
	}
	if len(k.chunks) > 0 {
		k.avgLen = float64(total) / float64(len(k.chunks))
	}
	return k, nil
}

// Hit is one retrieved passage.
type Hit struct {
	Title string
	Page  string
	URL   string
	Text  string
	Score float64
}

// Search ranks passages against the query with BM25 and returns the best n.
func (k *Knowledge) Search(query string, n int) []Hit {
	q := tokens(query)
	if len(q) == 0 {
		return nil
	}
	const k1, b = 1.2, 0.75
	N := float64(len(k.chunks))
	var hits []Hit
	for _, c := range k.chunks {
		score := 0.0
		for _, t := range q {
			f := float64(c.terms[t])
			if f == 0 {
				continue
			}
			idf := math.Log(1 + (N-float64(k.df[t])+0.5)/(float64(k.df[t])+0.5))
			score += idf * (f * (k1 + 1)) / (f + k1*(1-b+b*float64(c.length)/k.avgLen))
		}
		if score > 0 {
			hits = append(hits, Hit{Title: c.title, Page: c.page, URL: c.url, Text: c.text, Score: score})
		}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	if len(hits) > n {
		hits = hits[:n]
	}
	return hits
}
