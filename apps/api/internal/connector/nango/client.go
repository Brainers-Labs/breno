// Package nango is Breno's client for a self-hosted Nango (ADR-015): Nango
// owns OAuth/API-key auth, token storage and refresh for 1,000+ APIs and
// proxies authenticated calls; Breno owns which workspace a connection
// belongs to, what may be done with it (actionpolicy + approvals) and audit.
package nango

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Client talks to Nango's public API with an environment secret key.
type Client struct {
	baseURL   string
	secretKey string
	publicURL string // the server as browsers reach it (Connect UI)
	http      *http.Client
	bases     sync.Map // provider → proxy base URL
}

// ErrNotConfigured: no Nango server/secret configured for this deployment.
var ErrNotConfigured = errors.New("connections are not configured (Nango)")

// New returns a client, or nil when baseURL or secretKey is empty.
func New(baseURL, secretKey string) *Client {
	if baseURL == "" || secretKey == "" {
		return nil
	}
	return &Client{
		baseURL:   strings.TrimRight(baseURL, "/"),
		secretKey: secretKey,
		publicURL: strings.TrimRight(baseURL, "/"),
		http:      &http.Client{Timeout: 30 * time.Second},
	}
}

// WithPublicURL sets the server URL browsers use, when it differs from the
// one the API calls (e.g. an in-cluster service vs a public hostname).
func (c *Client) WithPublicURL(u string) *Client {
	if c != nil && u != "" {
		c.publicURL = strings.TrimRight(u, "/")
	}
	return c
}

// APIError is a non-2xx answer from Nango (not from a proxied provider).
type APIError struct {
	Status int
	Code   string
	Body   string
}

func (e *APIError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("nango: %d %s", e.Status, e.Code)
	}
	return fmt.Sprintf("nango: %d", e.Status)
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body any, headers map[string]string) (int, []byte, error) {
	if c == nil {
		return 0, nil, ErrNotConfigured
	}
	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.secretKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("nango: %w", err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	return resp.StatusCode, out, err
}

// call is do() for Nango's own endpoints: non-2xx becomes an APIError.
func (c *Client) call(ctx context.Context, method, path string, query url.Values, body, out any) error {
	status, raw, err := c.do(ctx, method, path, query, body, nil)
	if err != nil {
		return err
	}
	if status < 200 || status > 299 {
		var e struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		return &APIError{Status: status, Code: e.Error.Code, Body: truncate(string(raw), 500)}
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// Integration is a provider configured in Nango (e.g. Slack with Breno's
// OAuth app credentials).
type Integration struct {
	UniqueKey   string `json:"unique_key"`
	Provider    string `json:"provider"`
	DisplayName string `json:"display_name"`
	Logo        string `json:"logo"`
}

// ListIntegrations returns the configured integrations.
func (c *Client) ListIntegrations(ctx context.Context) ([]Integration, error) {
	var out struct {
		Data []Integration `json:"data"`
	}
	if err := c.call(ctx, http.MethodGet, "/integrations", nil, nil, &out); err != nil {
		return nil, err
	}
	return out.Data, nil
}

// Provider is an API Nango knows how to connect (its providers catalog,
// ~1,000 entries), whether or not this server has an integration for it.
type Provider struct {
	Name        string   `json:"name"`
	DisplayName string   `json:"display_name"`
	Categories  []string `json:"categories"`
	AuthMode    string   `json:"auth_mode"`
	LogoURL     string   `json:"logo_url"`
}

// ListProviders returns Nango's provider catalog.
func (c *Client) ListProviders(ctx context.Context) ([]Provider, error) {
	var out struct {
		Data []Provider `json:"data"`
	}
	if err := c.call(ctx, http.MethodGet, "/providers", nil, nil, &out); err != nil {
		return nil, err
	}
	return out.Data, nil
}

// EndUser identifies who is connecting, and for which workspace.
type EndUser struct {
	ID          string
	Email       string
	DisplayName string
	OrgID       string
	OrgName     string
}

// ConnectSession lets a browser run Nango's Connect UI for one end user.
type ConnectSession struct {
	Token       string    `json:"token"`
	ConnectLink string    `json:"connect_link"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// CreateConnectSession opens a Connect UI session limited to integrations.
// Connections made in it carry the workspace (organization) and user, which
// is how Breno later attributes them.
func (c *Client) CreateConnectSession(ctx context.Context, u EndUser, integrations []string) (*ConnectSession, error) {
	body := map[string]any{
		"end_user":     map[string]any{"id": u.ID, "email": u.Email, "display_name": u.DisplayName},
		"organization": map[string]any{"id": u.OrgID, "display_name": u.OrgName},
		"tags":         map[string]string{"workspace_id": u.OrgID, "user_id": u.ID},
	}
	if len(integrations) > 0 {
		body["allowed_integrations"] = integrations
	}
	var out struct {
		Data ConnectSession `json:"data"`
	}
	if err := c.call(ctx, http.MethodPost, "/connect/sessions", nil, body, &out); err != nil {
		return nil, err
	}
	c.pointAtServer(&out.Data)
	return &out.Data, nil
}

// pointAtServer makes the Connect UI talk to this server: it talks to Nango
// Cloud unless told otherwise (Nango's frontend SDK does the same with
// apiURL).
func (c *Client) pointAtServer(s *ConnectSession) {
	if link, err := url.Parse(s.ConnectLink); err == nil && s.ConnectLink != "" {
		q := link.Query()
		if q.Get("apiURL") == "" {
			q.Set("apiURL", c.publicURL)
			link.RawQuery = q.Encode()
			s.ConnectLink = link.String()
		}
	}
}

// CreateReconnectSession opens a Connect UI session that re-authorizes an
// existing connection (POST /connect/sessions/reconnect): the user signs in
// again and Nango replaces the credentials of connectionID in place, so the
// connection id — and the Breno row keyed by it, with its sync settings and
// the items attributed to it — stays the same.
func (c *Client) CreateReconnectSession(ctx context.Context, connectionID, integration string) (*ConnectSession, error) {
	body := map[string]any{"connection_id": connectionID, "integration_id": integration}
	var out struct {
		Data ConnectSession `json:"data"`
	}
	if err := c.call(ctx, http.MethodPost, "/connect/sessions/reconnect", nil, body, &out); err != nil {
		return nil, err
	}
	c.pointAtServer(&out.Data)
	return &out.Data, nil
}

// Connection is one connected account in Nango.
type Connection struct {
	ID                string         `json:"connection_id"`
	ProviderConfigKey string         `json:"provider_config_key"`
	Provider          string         `json:"provider"`
	Tags              map[string]any `json:"tags"`
	EndUser           *struct {
		ID           string `json:"id"`
		Email        string `json:"email"`
		Organization *struct {
			ID string `json:"id"`
		} `json:"organization"`
	} `json:"end_user"`
	Errors           []any          `json:"errors"`
	ConnectionConfig map[string]any `json:"connection_config"`
	CreatedAt        time.Time      `json:"created_at"`
}

// WorkspaceID is the workspace a connection was made for ("" if unknown).
func (c Connection) WorkspaceID() string {
	if c.EndUser != nil && c.EndUser.Organization != nil && c.EndUser.Organization.ID != "" {
		return c.EndUser.Organization.ID
	}
	if v, ok := c.Tags["workspace_id"].(string); ok {
		return v
	}
	return ""
}

// connectionsPageSize is how many connections ListConnections asks Nango
// for per page.
const connectionsPageSize = 100

// maxConnectionPages bounds ListConnections (100,000 connections).
const maxConnectionPages = 1000

// ListConnections lists the connections made for a workspace, page by page
// (limit/page). A server that ignores paging (returns the same connections
// again) or returns a short page ends the listing.
func (c *Client) ListConnections(ctx context.Context, workspaceID string) ([]Connection, error) {
	var kept []Connection
	seen := map[string]bool{}
	for page := 0; page < maxConnectionPages; page++ {
		var out struct {
			Connections []Connection `json:"connections"`
		}
		q := url.Values{
			"endUserOrganizationId": {workspaceID},
			"limit":                 {strconv.Itoa(connectionsPageSize)},
			"page":                  {strconv.Itoa(page)},
		}
		if err := c.call(ctx, http.MethodGet, "/connections", q, nil, &out); err != nil {
			return nil, err
		}
		fresh := 0
		for _, conn := range out.Connections {
			key := conn.ProviderConfigKey + "/" + conn.ID
			if seen[key] {
				continue
			}
			seen[key] = true
			fresh++
			// Defense in depth: never trust a filter we didn't verify.
			if conn.WorkspaceID() == workspaceID {
				kept = append(kept, conn)
			}
		}
		if len(out.Connections) < connectionsPageSize || fresh == 0 {
			break
		}
	}
	return kept, nil
}

// GetConnection returns one connection (without credentials in logs).
func (c *Client) GetConnection(ctx context.Context, connectionID, integration string) (*Connection, error) {
	var out Connection
	q := url.Values{"provider_config_key": {integration}}
	if err := c.call(ctx, http.MethodGet, "/connection/"+url.PathEscape(connectionID), q, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ErrNoBearer: the connection's credentials aren't a bearer token.
var ErrNoBearer = errors.New("this connection has no token that can be sent to an MCP server")

// BearerToken returns a connection's current access token (Nango refreshes
// it when needed) or API key, for servers that take it as a bearer token
// (remote MCP servers). The token is for one request: never store or log it.
func (c *Client) BearerToken(ctx context.Context, connectionID, integration string) (string, error) {
	var out struct {
		Credentials struct {
			AccessToken string `json:"access_token"`
			APIKey      string `json:"apiKey"`
		} `json:"credentials"`
	}
	q := url.Values{"provider_config_key": {integration}}
	if err := c.call(ctx, http.MethodGet, "/connection/"+url.PathEscape(connectionID), q, nil, &out); err != nil {
		return "", err
	}
	if t := out.Credentials.AccessToken; t != "" {
		return t, nil
	}
	if k := out.Credentials.APIKey; k != "" {
		return k, nil
	}
	return "", ErrNoBearer
}

// DeleteConnection removes a connection (and revokes Nango's stored tokens).
func (c *Client) DeleteConnection(ctx context.Context, connectionID, integration string) error {
	q := url.Values{"provider_config_key": {integration}}
	return c.call(ctx, http.MethodDelete, "/connection/"+url.PathEscape(connectionID), q, nil, nil)
}

// ProxyResponse is the provider's answer, passed through.
type ProxyResponse struct {
	Status int
	Body   []byte
}

// Proxy calls the provider's API as the connection: Nango adds the
// credentials (refreshing them when needed) and forwards the request to the
// provider's base URL + path.
func (c *Client) Proxy(ctx context.Context, method, path string, query url.Values, body any, connectionID, integration string) (*ProxyResponse, error) {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	status, raw, err := c.do(ctx, method, "/proxy"+path, query, body, map[string]string{
		"Connection-Id":       connectionID,
		"Provider-Config-Key": integration,
	})
	if err != nil {
		return nil, err
	}
	return &ProxyResponse{Status: status, Body: raw}, nil
}
