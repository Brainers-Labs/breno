package brands

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"company-brain/api/internal/ai/providers"
	"company-brain/api/internal/shared/httpclient"
	"company-brain/api/internal/shared/httpx"

	"github.com/google/uuid"
	"golang.org/x/net/html"
)

// LLM resolves the workspace's model.
type LLM interface {
	For(ctx context.Context, orgID uuid.UUID, agentName string) providers.ModelProvider
}

// Billing charges the coin wallet (the summary is a model call).
type Billing interface {
	Debit(ctx context.Context, orgID uuid.UUID, coins int64, idempotencyKey, reason string) error
	Refund(ctx context.Context, orgID uuid.UUID, coins int64, idempotencyKey, reason string) error
}

// extractCoins is what one extraction costs (one summarizing model call).
const extractCoins = 3

// Extractor reads a company's website into a brand profile.
type Extractor struct {
	client  *http.Client
	llm     LLM
	billing Billing
}

func NewExtractor(llm LLM) *Extractor {
	return &Extractor{client: httpclient.SSRFSafeClient(15 * time.Second), llm: llm}
}

// SetBilling charges extractions to the coin wallet.
func (e *Extractor) SetBilling(b Billing) { e.billing = b }

var (
	hexColor   = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	cssHex     = regexp.MustCompile(`#([0-9A-Fa-f]{6}|[0-9A-Fa-f]{3})\b`)
	cssFont    = regexp.MustCompile(`font-family\s*:\s*([^;}{]+)`)
	googleFont = regexp.MustCompile(`family=([^&:"']+)`)
	spaces     = regexp.MustCompile(`\s+`)
)

// NormalizeURL accepts "brand.com" or a full URL and returns an https URL.
func NormalizeURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, httpx.Invalid("paste your website's address")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || !strings.Contains(u.Host, ".") {
		return nil, httpx.Invalid("that doesn't look like a website address")
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return nil, httpx.Invalid("website must be http or https")
	}
	return u, nil
}

func (e *Extractor) get(ctx context.Context, u string, limit int64) ([]byte, string, error) {
	parsed, err := url.Parse(u)
	if err != nil {
		return nil, "", err
	}
	if err := httpclient.IsURLSafe(parsed); err != nil {
		return nil, "", httpx.Invalid("that address can't be read: %v", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Accept", "text/html,text/css,*/*;q=0.8")
	res, err := e.client.Do(req)
	if err != nil {
		return nil, "", httpx.Upstream("couldn't reach %s", parsed.Host)
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 {
		return nil, "", httpx.Upstream("%s answered %d", parsed.Host, res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, limit))
	return body, res.Request.URL.String(), err
}

// page is what the HTML gives us directly.
type page struct {
	title, description, siteName, themeColor, ogImage, icon string
	stylesheets, fontLinks, pricingLinks                    []string
	inlineCSS                                               strings.Builder
	text                                                    strings.Builder
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

func parse(body []byte, base *url.URL) *page {
	p := &page{}
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return p
	}
	abs := func(ref string) string {
		r, err := url.Parse(strings.TrimSpace(ref))
		if err != nil {
			return ""
		}
		return base.ResolveReference(r).String()
	}
	var walk func(n *html.Node, skip bool)
	walk = func(n *html.Node, skip bool) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "script", "noscript", "svg", "template":
				return
			case "style":
				if n.FirstChild != nil {
					p.inlineCSS.WriteString(n.FirstChild.Data)
				}
				return
			case "title":
				if n.FirstChild != nil && p.title == "" {
					p.title = strings.TrimSpace(n.FirstChild.Data)
				}
			case "meta":
				name := strings.ToLower(attr(n, "name") + attr(n, "property"))
				content := strings.TrimSpace(attr(n, "content"))
				switch name {
				case "description", "og:description":
					if p.description == "" {
						p.description = content
					}
				case "og:site_name":
					p.siteName = content
				case "theme-color":
					p.themeColor = content
				case "og:image":
					p.ogImage = abs(content)
				}
			case "link":
				rel := strings.ToLower(attr(n, "rel"))
				href := attr(n, "href")
				switch {
				case strings.Contains(rel, "stylesheet") && strings.Contains(href, "fonts.googleapis.com"):
					p.fontLinks = append(p.fontLinks, href)
				case strings.Contains(rel, "stylesheet"):
					if len(p.stylesheets) < 4 {
						p.stylesheets = append(p.stylesheets, abs(href))
					}
				case strings.Contains(rel, "apple-touch-icon"):
					p.icon = abs(href)
				case strings.Contains(rel, "icon") && p.icon == "":
					p.icon = abs(href)
				}
			case "a":
				href := attr(n, "href")
				if strings.Contains(strings.ToLower(href), "pricing") && len(p.pricingLinks) < 2 {
					p.pricingLinks = append(p.pricingLinks, abs(href))
				}
			}
			if s := attr(n, "style"); s != "" {
				p.inlineCSS.WriteString(s + ";")
			}
		}
		if n.Type == html.TextNode && !skip && p.text.Len() < 7000 {
			t := strings.TrimSpace(spaces.ReplaceAllString(n.Data, " "))
			if len(t) > 1 {
				p.text.WriteString(t + "\n")
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, skip)
		}
	}
	walk(doc, false)
	return p
}

func expandHex(h string) string {
	h = strings.ToUpper(strings.TrimPrefix(h, "#"))
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	return "#" + h
}

// isNeutral drops near-greys, which every site uses and which say nothing
// about the brand.
func isNeutral(hex string) bool {
	var r, g, b int
	if _, err := fmt.Sscanf(hex, "#%02X%02X%02X", &r, &g, &b); err != nil {
		return true
	}
	max, min := r, r
	for _, v := range []int{g, b} {
		if v > max {
			max = v
		}
		if v < min {
			min = v
		}
	}
	return max-min < 18
}

// brandColors ranks the colors used in the site's CSS by frequency,
// theme-color first.
func brandColors(theme, css string) []string {
	counts := map[string]int{}
	for _, m := range cssHex.FindAllString(css, -1) {
		counts[expandHex(m)]++
	}
	type kv struct {
		k string
		v int
	}
	var all []kv
	for k, v := range counts {
		if !isNeutral(k) {
			all = append(all, kv{k, v})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].v > all[j].v || (all[i].v == all[j].v && all[i].k < all[j].k) })
	out := []string{}
	if t := cssHex.FindString(theme); t != "" {
		out = append(out, expandHex(t))
	}
	for _, c := range all {
		if len(out) >= 6 {
			break
		}
		if c.k != "" && (len(out) == 0 || !contains(out, c.k)) {
			out = append(out, c.k)
		}
	}
	// Dark and light anchors are part of most palettes; keep the most used.
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

var genericFonts = map[string]bool{"inherit": true, "initial": true, "sans-serif": true, "serif": true, "monospace": true,
	"system-ui": true, "-apple-system": true, "blinkmacsystemfont": true, "segoe ui": true, "arial": true, "helvetica": true,
	"helvetica neue": true, "ui-sans-serif": true, "ui-serif": true, "ui-monospace": true, "roboto": false, "cursive": true,
	"apple color emoji": true, "segoe ui emoji": true, "segoe ui symbol": true, "noto color emoji": true, "var": true}

func brandFonts(fontLinks []string, css string) []string {
	counts := map[string]int{}
	for _, l := range fontLinks {
		for _, m := range googleFont.FindAllStringSubmatch(l, -1) {
			for _, fam := range strings.Split(m[1], "|") {
				name, _ := url.QueryUnescape(strings.ReplaceAll(fam, "+", " "))
				counts[strings.TrimSpace(name)] += 5
			}
		}
	}
	for _, m := range cssFont.FindAllStringSubmatch(css, -1) {
		first := strings.Split(m[1], ",")[0]
		first = strings.Trim(strings.TrimSpace(first), `"'`)
		if strings.HasPrefix(first, "var(") || first == "" {
			continue
		}
		if genericFonts[strings.ToLower(first)] {
			continue
		}
		counts[first]++
	}
	type kv struct {
		k string
		v int
	}
	var all []kv
	for k, v := range counts {
		if k != "" {
			all = append(all, kv{k, v})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].v > all[j].v || (all[i].v == all[j].v && all[i].k < all[j].k) })
	out := []string{}
	for _, f := range all {
		if len(out) == 3 {
			break
		}
		out = append(out, f.k)
	}
	return out
}

const summarizePrompt = `You turn a company's website text into a brand profile for AI agents that write and design on the company's behalf.
Use ONLY the website text provided. If something isn't stated, leave it empty — never invent prices, products or claims.
Respond with ONLY JSON:
{"name": string, "tagline": string, "business": string (2-3 sentences: what they do and for whom), "audience": string,
 "voice": string (how they sound: tone, formality, vocabulary), "offerings": string (products/services, one per line),
 "pricing": string (plans and prices exactly as stated, or ""), "dos": [string], "donts": [string]}`

// Extract fetches and summarizes a website.
func (e *Extractor) Extract(ctx context.Context, orgID uuid.UUID, rawURL string) (*Input, error) {
	u, err := NormalizeURL(rawURL)
	if err != nil {
		return nil, err
	}
	body, final, err := e.get(ctx, u.String(), 3<<20)
	if err != nil {
		return nil, err
	}
	base, _ := url.Parse(final)
	p := parse(body, base)

	css := p.inlineCSS.String()
	for _, s := range p.stylesheets {
		if b, _, err := e.get(ctx, s, 600<<10); err == nil {
			css += "\n" + string(b)
		}
	}
	pricingText := ""
	for _, l := range p.pricingLinks {
		if b, final, err := e.get(ctx, l, 2<<20); err == nil {
			pu, _ := url.Parse(final)
			pp := parse(b, pu)
			pricingText = clip(pp.text.String(), 4000)
			break
		}
	}

	in := &Input{
		Name:       firstNonEmpty(p.siteName, strings.TrimSpace(strings.Split(p.title, "|")[0]), base.Hostname()),
		WebsiteURL: base.Scheme + "://" + base.Host,
		LogoURL:    firstNonEmpty(p.icon, p.ogImage),
		Colors:     brandColors(p.themeColor, css),
		Fonts:      brandFonts(p.fontLinks, css),
		Business:   p.description,
	}

	if e.llm != nil {
		key := "brand_extract_" + uuid.NewString()
		if e.billing != nil {
			if err := e.billing.Debit(ctx, orgID, extractCoins, key, "brand profile extraction"); err != nil {
				return nil, err
			}
		}
		summary, err := e.summarize(ctx, orgID, base.String(), p, pricingText)
		if err != nil {
			if e.billing != nil {
				_ = e.billing.Refund(ctx, orgID, extractCoins, key+"_refund", "brand extraction failed")
			}
			// Keep what the page itself told us; the summary is a bonus.
			return in, nil
		}
		in.Name = firstNonEmpty(summary.Name, in.Name)
		in.Tagline = summary.Tagline
		in.Business = firstNonEmpty(summary.Business, in.Business)
		in.Audience, in.Voice, in.Offerings, in.Pricing = summary.Audience, summary.Voice, summary.Offerings, summary.Pricing
		in.Dos, in.Donts = summary.Dos, summary.Donts
	}
	return in, nil
}

type summary struct {
	Name      string   `json:"name"`
	Tagline   string   `json:"tagline"`
	Business  string   `json:"business"`
	Audience  string   `json:"audience"`
	Voice     string   `json:"voice"`
	Offerings string   `json:"offerings"`
	Pricing   string   `json:"pricing"`
	Dos       []string `json:"dos"`
	Donts     []string `json:"donts"`
}

func (e *Extractor) summarize(ctx context.Context, orgID uuid.UUID, site string, p *page, pricing string) (*summary, error) {
	model := e.llm.For(ctx, orgID, "BrandExtractor")
	if model == nil {
		return nil, fmt.Errorf("no model")
	}
	prompt := fmt.Sprintf("WEBSITE: %s\nTITLE: %s\nDESCRIPTION: %s\n\nPAGE TEXT:\n%s\n\nPRICING PAGE TEXT:\n%s",
		site, p.title, p.description, clip(p.text.String(), 6000), pricing)
	cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	res, err := model.Generate(cctx, providers.GenerateRequest{SystemPrompt: summarizePrompt, UserPrompt: prompt, MaxTokens: 1200, Temperature: 0.1, JSONMode: true})
	if err != nil {
		return nil, err
	}
	raw := strings.TrimSpace(res.Content)
	raw = strings.TrimPrefix(strings.TrimPrefix(raw, "```json"), "```")
	raw = strings.TrimSuffix(raw, "```")
	var s summary
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}
