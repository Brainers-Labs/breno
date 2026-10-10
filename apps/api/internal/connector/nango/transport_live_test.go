package nango

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
)

// TestLiveProxyTransport runs against a real Nango (opt-in): a connection on
// a provider whose base URL is an echo service (e.g. "bitdefender" with
// connection_config ACCESS_URL=https://httpbin.org/anything). It proves
// Nango forwards what ProxyTransport sends: path, query, prefixed headers,
// and credentials injected by Nango rather than the provider's own.
//
//	NANGO_LIVE_URL=http://localhost:3013 NANGO_LIVE_KEY=... NANGO_LIVE_CONNECTION=echo-1 \
//	NANGO_LIVE_INTEGRATION=zz-echo NANGO_LIVE_PROVIDER=bitdefender go test -run Live ./internal/connector/nango/
func TestLiveProxyTransport(t *testing.T) {
	server, key := os.Getenv("NANGO_LIVE_URL"), os.Getenv("NANGO_LIVE_KEY")
	conn, integ, prov := os.Getenv("NANGO_LIVE_CONNECTION"), os.Getenv("NANGO_LIVE_INTEGRATION"), os.Getenv("NANGO_LIVE_PROVIDER")
	if server == "" || key == "" || conn == "" {
		t.Skip("set NANGO_LIVE_* to run against a real Nango")
	}
	c := New(server, key)
	nc, err := c.GetConnection(context.Background(), conn, integ)
	if err != nil {
		t.Fatal(err)
	}
	hc, err := c.ProxyClient(context.Background(), conn, integ, prov, nc.ConnectionConfig)
	if err != nil {
		t.Fatal(err)
	}
	base := resolveTemplate(mustBase(t, c, prov), nc.ConnectionConfig)
	req, _ := http.NewRequest(http.MethodGet, strings.TrimRight(base, "/")+"/v1/items?page=2&q=a+b", nil)
	req.Header.Set("Authorization", "Bearer providers-own-token")
	req.Header.Set("Notion-Version", "2022-06-28")
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var echo struct {
		URL     string            `json:"url"`
		Args    map[string]string `json:"args"`
		Headers map[string]string `json:"headers"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&echo); err != nil {
		t.Fatalf("status %d: %v", resp.StatusCode, err)
	}
	t.Logf("upstream saw %s %v", echo.URL, echo.Headers)
	if !strings.HasSuffix(strings.SplitN(echo.URL, "?", 2)[0], "/v1/items") || echo.Args["page"] != "2" || echo.Args["q"] != "a b" {
		t.Fatalf("path/query not forwarded: %s %v", echo.URL, echo.Args)
	}
	if echo.Headers["Notion-Version"] != "2022-06-28" || echo.Headers["Accept"] != "application/vnd.github+json" {
		t.Fatalf("provider headers not forwarded: %v", echo.Headers)
	}
	if strings.Contains(echo.Headers["Authorization"], "providers-own-token") || echo.Headers["Authorization"] == "" {
		t.Fatalf("Nango must inject the connection's credentials: %q", echo.Headers["Authorization"])
	}
}

func mustBase(t *testing.T, c *Client, provider string) string {
	b, err := c.proxyBase(context.Background(), provider)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
