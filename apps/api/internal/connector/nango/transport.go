package nango

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrOutsideProvider: a provider tried to call a host that isn't its API.
// Such requests are refused rather than sent without (or with the wrong)
// credentials.
var ErrOutsideProvider = errors.New("request is outside the connection's API, so it wasn't sent")

// ProxyTransport sends a provider's ordinary API requests through Nango's
// proxy for one connection: "https://api.github.com/repos/x" becomes
// "<nango>/proxy/repos/x" with the connection headers, and Nango injects the
// connection's credentials. Native connectors therefore sync over Nango
// connections without code of their own for auth or token refresh.
//
// Nango forwards only headers prefixed "Nango-Proxy-" (verified against
// 0.71.10), so provider headers such as Notion-Version or a GitHub Accept
// are re-sent with that prefix; the provider's own Authorization header is
// dropped.
type ProxyTransport struct {
	client       *Client
	baseURL      *url.URL
	connectionID string
	integration  string
	next         http.RoundTripper
}

// headers never forwarded to the provider.
var dropHeaders = map[string]bool{
	"authorization": true, "host": true, "content-length": true, "connection": true,
	"accept-encoding": true, "user-agent": true, "content-type": true,
}

func (t *ProxyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rest, ok := t.relative(req.URL)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrOutsideProvider, req.URL.Host)
	}
	target := t.client.baseURL + "/proxy" + rest
	if req.URL.RawQuery != "" {
		target += "?" + req.URL.RawQuery
	}
	out, err := http.NewRequestWithContext(req.Context(), req.Method, target, req.Body) // #nosec G704 -- URL is the operator/provider-configured API endpoint; calls are timeout-bounded
	if err != nil {
		return nil, err
	}
	out.ContentLength, out.GetBody = req.ContentLength, req.GetBody
	for k, vs := range req.Header {
		if dropHeaders[strings.ToLower(k)] {
			continue
		}
		for _, v := range vs {
			out.Header.Add("Nango-Proxy-"+k, v)
		}
	}
	if ct := req.Header.Get("Content-Type"); ct != "" {
		out.Header.Set("Content-Type", ct)
	}
	out.Header.Set("Authorization", "Bearer "+t.client.secretKey)
	out.Header.Set("Connection-Id", t.connectionID)
	out.Header.Set("Provider-Config-Key", t.integration)
	resp, err := t.next.RoundTrip(out)
	if err != nil {
		return nil, err
	}
	resp.Request = req // providers see the URL they asked for
	return resp, nil
}

// relative returns the path (from the provider's proxy base) of a URL on the
// connection's API.
func (t *ProxyTransport) relative(u *url.URL) (string, bool) {
	if !strings.EqualFold(u.Scheme, t.baseURL.Scheme) || !strings.EqualFold(u.Host, t.baseURL.Host) {
		return "", false
	}
	base := strings.TrimRight(t.baseURL.EscapedPath(), "/")
	p := u.EscapedPath()
	if base != "" {
		if p != base && !strings.HasPrefix(p, base+"/") {
			return "", false
		}
		p = strings.TrimPrefix(p, base)
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p, true
}

// ProxyClient returns an HTTP client whose requests to the connection's API
// go through Nango. The provider's proxy base URL comes from Nango itself
// (resolving ${connectionConfig.*} from the connection).
func (c *Client) ProxyClient(ctx context.Context, connectionID, integration, provider string, connectionConfig map[string]any) (*http.Client, error) {
	if c == nil {
		return nil, ErrNotConfigured
	}
	raw, err := c.proxyBase(ctx, provider)
	if err != nil {
		return nil, err
	}
	base, err := url.Parse(resolveTemplate(raw, connectionConfig))
	if err != nil || base.Host == "" {
		return nil, fmt.Errorf("nango: provider %s has no usable proxy base URL", provider)
	}
	next := c.http.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	return &http.Client{
		Timeout:   60 * time.Second,
		Transport: &ProxyTransport{client: c, baseURL: base, connectionID: connectionID, integration: integration, next: next},
	}, nil
}

func (c *Client) proxyBase(ctx context.Context, provider string) (string, error) {
	if v, ok := c.bases.Load(provider); ok {
		return v.(string), nil
	}
	var out struct {
		Data struct {
			Proxy struct {
				BaseURL string `json:"base_url"`
			} `json:"proxy"`
		} `json:"data"`
	}
	if err := c.call(ctx, http.MethodGet, "/providers/"+url.PathEscape(provider), nil, nil, &out); err != nil {
		return "", err
	}
	if out.Data.Proxy.BaseURL == "" {
		return "", fmt.Errorf("nango: provider %s doesn't support the proxy", provider)
	}
	c.bases.Store(provider, out.Data.Proxy.BaseURL)
	return out.Data.Proxy.BaseURL, nil
}

// resolveTemplate fills "${connectionConfig.key}" placeholders and takes the
// first non-empty alternative of "a || b".
func resolveTemplate(s string, cfg map[string]any) string {
	for _, alt := range strings.Split(s, "||") {
		alt = strings.TrimSpace(alt)
		missing := false
		for {
			i := strings.Index(alt, "${connectionConfig.")
			if i < 0 {
				break
			}
			j := strings.Index(alt[i:], "}")
			if j < 0 {
				break
			}
			key := alt[i+len("${connectionConfig.") : i+j]
			v, _ := cfg[key].(string)
			if v == "" {
				missing = true
			}
			alt = alt[:i] + v + alt[i+j+1:]
		}
		if !missing && alt != "" {
			return alt
		}
	}
	return ""
}
