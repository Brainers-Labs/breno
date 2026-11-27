package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"company-brain/api/internal/connector/domain"
)

// This file holds what Teams, OneDrive, Outlook, and SharePoint all share:
// one Entra (Azure AD) app registration behind CONNECTOR_MICROSOFT_*, one
// token-refresh call, and one Microsoft Graph HTTP client. Each provider
// still owns its own Sync* logic — only the auth plumbing is common.

const msGraphBase = "https://graph.microsoft.com/v1.0"

// msOAuthCredential is the shape every Microsoft-family provider's
// credential payload takes — the same one connector_handler.go's OAuth
// Callback writes.
type msOAuthCredential struct {
	Token        string `json:"token"`
	RefreshToken string `json:"refresh_token"`
}

func parseMSOAuthCredential(cred *domain.ConnectorCredential, providerName string) (msOAuthCredential, error) {
	if cred == nil || len(cred.EncryptedPayload) == 0 {
		return msOAuthCredential{}, fmt.Errorf("%s: no credential configured", providerName)
	}
	var payload msOAuthCredential
	if err := json.Unmarshal(cred.EncryptedPayload, &payload); err != nil {
		return msOAuthCredential{}, fmt.Errorf("%s: invalid credential payload: %w", providerName, err)
	}
	if payload.Token == "" {
		return msOAuthCredential{}, fmt.Errorf("%s: credential payload has no token", providerName)
	}
	return payload, nil
}

// refreshMicrosoftToken exchanges a refresh token for a new access token
// against the same tenant/app CONNECTOR_MICROSOFT_* config that issued it
// (internal/connector/oauth.Registry.microsoftConfig at authorization
// time). Microsoft Graph refresh tokens rotate on every use — the
// response's refresh_token must replace the stored one, not just the
// access token.
func refreshMicrosoftToken(ctx context.Context, refreshToken string) (accessToken, newRefreshToken string, err error) {
	clientID := os.Getenv("CONNECTOR_MICROSOFT_CLIENT_ID")
	clientSecret := os.Getenv("CONNECTOR_MICROSOFT_CLIENT_SECRET")
	if clientID == "" || clientSecret == "" {
		return "", "", fmt.Errorf("microsoft: CONNECTOR_MICROSOFT_CLIENT_ID/SECRET not configured")
	}
	tenant := os.Getenv("CONNECTOR_MICROSOFT_TENANT_ID")
	if tenant == "" {
		tenant = "common"
	}

	form := url.Values{
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
	}
	tokenURL := fmt.Sprintf("https://login.microsoftonline.com/%s/oauth2/v2.0/token", tenant)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode())) // #nosec G704 -- URL is the operator/provider-configured API endpoint; calls are timeout-bounded
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req) // #nosec G704 -- URL is the operator/provider-configured API endpoint; calls are timeout-bounded
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", "", fmt.Errorf("microsoft: token refresh returned %d: %.300s", resp.StatusCode, string(body))
	}

	var result struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", "", fmt.Errorf("microsoft: invalid token refresh response: %w", err)
	}
	if result.AccessToken == "" {
		return "", "", fmt.Errorf("microsoft: token refresh response had no access_token")
	}
	if result.RefreshToken == "" {
		result.RefreshToken = refreshToken // some tenants don't rotate it
	}
	return result.AccessToken, result.RefreshToken, nil
}

// refreshMSCredential is the common RefreshCredentials body every
// Microsoft-family provider delegates to.
func refreshMSCredential(ctx context.Context, cred *domain.ConnectorCredential) (*domain.ConnectorCredential, error) {
	var current msOAuthCredential
	if err := json.Unmarshal(cred.EncryptedPayload, &current); err != nil {
		return nil, fmt.Errorf("microsoft: invalid stored credential: %w", err)
	}
	if current.RefreshToken == "" {
		return nil, fmt.Errorf("microsoft: no refresh_token on file — user must reconnect")
	}
	accessToken, refreshToken, err := refreshMicrosoftToken(ctx, current.RefreshToken)
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(msOAuthCredential{Token: accessToken, RefreshToken: refreshToken}) // #nosec G117 -- field is part of the outgoing provider request, not a log line
	if err != nil {
		return nil, err
	}
	refreshed := *cred
	refreshed.EncryptedPayload = payload
	return &refreshed, nil
}

// msGraphClient is a thin shared HTTP client for the four Graph-backed
// providers. A 401 maps to domain.ErrCredentialExpired so the sync engine's
// refresh-and-retry-once path (SyncEngine.runSync) kicks in instead of
// burning the normal backoff-retry budget on a request that can never
// succeed until the token is refreshed.
type msGraphClient struct {
	token  string
	client *http.Client
}

func newMSGraphClient(token string) *msGraphClient {
	return &msGraphClient{token: token, client: &http.Client{Timeout: 30 * time.Second}}
}

func (c *msGraphClient) get(ctx context.Context, path string, out interface{}) error {
	full := path
	if !strings.HasPrefix(path, "http") {
		full = msGraphBase + path
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, full, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return domain.ErrCredentialExpired
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return domain.NewHTTPError("microsoft graph "+path, resp, body)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(body, out)
}

// download fetches raw bytes from an absolute URL (e.g. a
// @microsoft.graph.downloadUrl pre-signed link, which needs no auth
// header of its own).
func (c *msGraphClient) download(ctx context.Context, downloadURL string, maxBytes int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("microsoft graph: download returned %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBytes))
}
