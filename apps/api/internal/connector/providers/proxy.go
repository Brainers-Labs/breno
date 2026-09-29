package providers

import (
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// Proxied is a provider that can sync through a Nango connection (ADR-015):
// the client's transport sends every API call through Nango's proxy, which
// injects and refreshes the connection's credentials. The provider then
// skips its own authentication — it never sees a token.
//
// opts carries connection details a provider needs to address its API
// (e.g. Jira's Atlassian site, "cloudId").
type Proxied interface {
	UseProxy(client *http.Client, opts map[string]string) error
}

// proxyCredential stands in for a token in proxy mode. The proxy transport
// replaces every Authorization header, so this value never leaves Breno.
const proxyCredential = "nango-proxy"

func (p *GitHubProvider) UseProxy(c *http.Client, _ map[string]string) error {
	p.client, p.token = c, proxyCredential
	return nil
}

func (p *SlackProvider) UseProxy(c *http.Client, _ map[string]string) error {
	p.client, p.botToken = c, proxyCredential
	return nil
}

func (p *GoogleDriveProvider) UseProxy(c *http.Client, _ map[string]string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.client, p.accessToken = c, proxyCredential
	p.tokenExpiry = time.Now().Add(100 * 365 * 24 * time.Hour) // never mint a service-account token
	return nil
}

func (p *NotionProvider) UseProxy(c *http.Client, _ map[string]string) error {
	p.client, p.token = c, proxyCredential
	return nil
}

func (p *LinearProvider) UseProxy(c *http.Client, _ map[string]string) error {
	p.client, p.apiKey = c, proxyCredential
	return nil
}

// JiraProxyBase is Jira Cloud's API through Atlassian's gateway, which is
// how OAuth (3LO) apps — and so Nango — reach a site.
func JiraProxyBase(cloudID string) string {
	return "https://api.atlassian.com/ex/jira/" + url.PathEscape(cloudID)
}

func (p *JiraProvider) UseProxy(c *http.Client, opts map[string]string) error {
	cloudID := opts["cloudId"]
	if cloudID == "" {
		return fmt.Errorf("jira: the connection has no Atlassian site; reconnect Jira")
	}
	p.client, p.email, p.token = c, proxyCredential, proxyCredential
	p.baseURL = JiraProxyBase(cloudID)
	return nil
}
