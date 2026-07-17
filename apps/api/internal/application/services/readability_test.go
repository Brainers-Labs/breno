package services

import (
	"log/slog"
	"net/url"
	"os"
	"strings"
	"testing"
)

// A realistic article page: the body is wrapped in the nav, ad rail and footer
// that a plain tag-strip would ingest as content.
const articleHTML = `<!DOCTYPE html>
<html><head><title>How Go Handles Concurrency | Example News</title></head>
<body>
  <nav><a href="/">Home</a><a href="/tech">Tech</a><a href="/subscribe">Subscribe now</a></nav>
  <aside class="ad"><p>ADVERTISEMENT: Buy our newsletter today!</p></aside>
  <article>
    <h1>How Go Handles Concurrency</h1>
    <p>Goroutines are lightweight threads managed by the Go runtime. They are multiplexed onto a smaller number of operating system threads, which makes them dramatically cheaper to create than native threads.</p>
    <p>Channels provide a typed conduit through which goroutines communicate. The language proverb is to share memory by communicating, rather than communicating by sharing memory, and that principle shapes most idiomatic Go concurrency code.</p>
    <p>The scheduler handles the work of assigning goroutines to threads, growing and shrinking stacks on demand as each goroutine needs more or less space to run its work.</p>
  </article>
  <footer><p>Copyright 2026 Example News. All rights reserved. Terms of service. Privacy policy.</p></footer>
</body></html>`

func newTestCaptureService() *CaptureService {
	return NewCaptureService(&mockDocRepo{}, &mockEvRepo{}, &mockJobRepo{}, nil, &mockTranscriber{},
		slog.New(slog.NewTextHandler(os.Stdout, nil)))
}

func TestExtractArticleStripsBoilerplate(t *testing.T) {
	svc := newTestCaptureService()
	u, _ := url.Parse("https://example.com/tech/go-concurrency")

	a := svc.extractArticle([]byte(articleHTML), u)

	if !a.viaReadability {
		t.Fatal("readability should have parsed a well-formed article page")
	}
	if !strings.Contains(a.text, "Goroutines are lightweight threads") {
		t.Errorf("the article body was lost: %q", a.text)
	}
	for _, boilerplate := range []string{"ADVERTISEMENT", "Subscribe now", "All rights reserved", "Privacy policy"} {
		if strings.Contains(a.text, boilerplate) {
			t.Errorf("boilerplate %q survived extraction — this is what the tag-strip used to ingest", boilerplate)
		}
	}
	if !strings.Contains(a.title, "How Go Handles Concurrency") {
		t.Errorf("title = %q, want the article headline", a.title)
	}
}

// The lead image is what carries a card visually, and a relative og:image must
// come back absolute or it will not load from our origin.
func TestExtractArticleResolvesLeadImage(t *testing.T) {
	svc := newTestCaptureService()
	u, _ := url.Parse("https://example.com/tech/go-concurrency")

	withImage := strings.Replace(articleHTML,
		"<head>", `<head><meta property="og:image" content="/media/hero.jpg">`, 1)

	a := svc.extractArticle([]byte(withImage), u)

	if a.image == "" {
		t.Fatal("no lead image extracted")
	}
	if !strings.HasPrefix(a.image, "https://example.com/") {
		t.Errorf("image = %q, want it resolved against the page origin", a.image)
	}
}

// Readability is permissive — it recovers text from loose markup and even a
// bare string — so the tag-strip fallback is a safety net, not a common path.
func TestExtractArticleHandlesLooseMarkup(t *testing.T) {
	svc := newTestCaptureService()
	u, _ := url.Parse("https://example.com/app")

	a := svc.extractArticle([]byte(`<html><body><div>shell content here</div></body></html>`), u)
	if !strings.Contains(a.text, "shell content here") {
		t.Errorf("loose markup lost its text: %q", a.text)
	}
}

// A page with no text at all yields nothing by either route; ProcessCapture
// turns that into an explicit "extracted empty content" failure rather than
// storing an empty document.
func TestExtractArticleOnTextlessPage(t *testing.T) {
	svc := newTestCaptureService()
	u, _ := url.Parse("https://example.com/x")

	a := svc.extractArticle([]byte(`<html><body><img src="a.png"></body></html>`), u)

	if a.viaReadability {
		t.Error("a textless page should not report a readability hit")
	}
	if strings.TrimSpace(a.text) != "" {
		t.Errorf("expected no text from an image-only page, got %q", a.text)
	}
}

func TestStripHTMLTagsRemovesScriptAndStyle(t *testing.T) {
	svc := newTestCaptureService()
	got := svc.stripHTMLTags(`<style>.a{color:red}</style><p>Hello</p><script>alert('x')</script>`)

	if strings.Contains(got, "color:red") || strings.Contains(got, "alert") {
		t.Errorf("script/style content survived: %q", got)
	}
	if !strings.Contains(got, "Hello") {
		t.Errorf("text was dropped: %q", got)
	}
}
