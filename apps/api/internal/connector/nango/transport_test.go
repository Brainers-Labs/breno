package nango

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeNangoProxy records what reaches Nango's /proxy and serves provider
// definitions.
func fakeNangoProxy(t *testing.T) (*Client, *[]*http.Request, *[]string) {
	var reqs []*http.Request
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/providers/"):
			base := map[string]string{
				"/providers/github-pat": "https://api.github.com",
				"/providers/slack":      "https://slack.com/api",
				"/providers/tmpl":       "https://${connectionConfig.subdomain}.example.com/api || https://fallback.example.com",
			}[r.URL.Path]
			w.Write([]byte(`{"data":{"proxy":{"base_url":"` + base + `"}}}`))
		case strings.HasPrefix(r.URL.Path, "/proxy/"):
			b, _ := io.ReadAll(r.Body)
			reqs = append(reqs, r)
			bodies = append(bodies, string(b))
			w.Header().Set("Link", `<https://api.github.com/x?page=2>; rel="next"`)
			w.WriteHeader(http.StatusTeapot)
			w.Write([]byte(`{"ok":true}`))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL, "sk-secret"), &reqs, &bodies
}

func TestProxyTransportRewritesProviderCalls(t *testing.T) {
	c, reqs, bodies := fakeNangoProxy(t)
	hc, err := c.ProxyClient(context.Background(), "conn-1", "github", "github-pat", nil)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodPost, "https://api.github.com/repos/acme/core/issues?state=open&per_page=50", strings.NewReader(`{"title":"x"}`))
	req.Header.Set("Authorization", "Bearer the-providers-own-token")
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	got := (*reqs)[0]
	if got.URL.Path != "/proxy/repos/acme/core/issues" || got.URL.RawQuery != "state=open&per_page=50" || got.Method != http.MethodPost {
		t.Fatalf("proxied %s %s?%s", got.Method, got.URL.Path, got.URL.RawQuery)
	}
	if got.Header.Get("Authorization") != "Bearer sk-secret" || got.Header.Get("Connection-Id") != "conn-1" || got.Header.Get("Provider-Config-Key") != "github" {
		t.Fatalf("nango headers %v", got.Header)
	}
	if got.Header.Get("Nango-Proxy-Accept") != "application/vnd.github+json" || got.Header.Get("Nango-Proxy-X-Github-Api-Version") != "2022-11-28" {
		t.Fatalf("provider headers must be forwarded with the Nango-Proxy- prefix: %v", got.Header)
	}
	if strings.Contains(strings.Join(got.Header.Values("Nango-Proxy-Authorization"), ""), "the-providers-own-token") {
		t.Fatal("the provider's own Authorization must never be forwarded")
	}
	if (*bodies)[0] != `{"title":"x"}` || got.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("body %q ct %q", (*bodies)[0], got.Header.Get("Content-Type"))
	}
	// Upstream status and headers reach the provider unchanged, with its own URL.
	if resp.StatusCode != http.StatusTeapot || resp.Header.Get("Link") == "" || resp.Request.URL.Host != "api.github.com" {
		t.Fatalf("response %d %v %v", resp.StatusCode, resp.Header, resp.Request.URL)
	}
}

func TestProxyTransportKeepsBasePathAndRefusesOtherHosts(t *testing.T) {
	c, reqs, _ := fakeNangoProxy(t)
	hc, err := c.ProxyClient(context.Background(), "conn-1", "slack", "slack", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := hc.Get("https://slack.com/api/conversations.history?channel=C1")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if (*reqs)[0].URL.Path != "/proxy/conversations.history" {
		t.Fatalf("base path must be stripped: %s", (*reqs)[0].URL.Path)
	}
	for _, u := range []string{"https://files.slack.com/files-pri/T1/x", "https://slack.com/other/thing", "http://slack.com/api/x", "https://evil.example/api"} {
		if _, err := hc.Get(u); !errors.Is(err, ErrOutsideProvider) {
			t.Fatalf("%s: %v", u, err)
		}
	}
	if len(*reqs) != 1 {
		t.Fatal("refused requests must not reach Nango")
	}
}

func TestResolveTemplate(t *testing.T) {
	for _, c := range []struct {
		tmpl string
		cfg  map[string]any
		want string
	}{
		{"https://api.github.com", nil, "https://api.github.com"},
		{"https://${connectionConfig.subdomain}.example.com/api || https://fallback.example.com", map[string]any{"subdomain": "acme"}, "https://acme.example.com/api"},
		{"https://${connectionConfig.subdomain}.example.com/api || https://fallback.example.com", nil, "https://fallback.example.com"},
		{"https://${connectionConfig.subdomain}.example.com", nil, ""},
	} {
		if got := resolveTemplate(c.tmpl, c.cfg); got != c.want {
			t.Errorf("resolveTemplate(%q) = %q, want %q", c.tmpl, got, c.want)
		}
	}
}
