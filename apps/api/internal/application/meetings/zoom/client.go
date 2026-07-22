package zoom

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// Client fetches a Server-to-Server OAuth access token and uses it to
// download a completed cloud recording. A fresh token is requested per
// download rather than cached: recording.completed events are infrequent
// (one per meeting), so the extra token call is not worth the complexity of
// tracking expiry.
type Client struct {
	AccountID    string
	ClientID     string
	ClientSecret string
	HTTPClient   *http.Client
}

func NewClient(accountID, clientID, clientSecret string) *Client {
	return &Client{
		AccountID:    accountID,
		ClientID:     clientID,
		ClientSecret: clientSecret,
		HTTPClient:   http.DefaultClient,
	}
}

type tokenResponse struct {
	AccessToken string `json:"access_token"`
}

// AccessToken exchanges the account-level S2S OAuth credentials for a bearer
// token, per Zoom's Server-to-Server OAuth app type (no per-user consent).
func (c *Client) AccessToken(ctx context.Context) (string, error) {
	form := url.Values{}
	form.Set("grant_type", "account_credentials")
	form.Set("account_id", c.AccountID)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://zoom.us/oauth/token?"+form.Encode(), nil)
	if err != nil {
		return "", err
	}
	basic := base64.StdEncoding.EncodeToString([]byte(c.ClientID + ":" + c.ClientSecret))
	req.Header.Set("Authorization", "Basic "+basic)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("zoom oauth request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<10))
		return "", fmt.Errorf("zoom oauth failed: status %d: %s", resp.StatusCode, string(body))
	}
	var tr tokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return "", fmt.Errorf("zoom oauth response decode: %w", err)
	}
	if tr.AccessToken == "" {
		return "", fmt.Errorf("zoom oauth response carried no access_token")
	}
	return tr.AccessToken, nil
}

// DownloadRecording streams a recording file's bytes, authenticated with the
// account's OAuth token (required — cloud recording download links are not
// public even with the /download suffix, for any non-open meeting).
func (c *Client) DownloadRecording(ctx context.Context, downloadURL, accessToken string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("zoom recording download failed: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<10))
		return nil, fmt.Errorf("zoom recording download failed: status %d: %s", resp.StatusCode, string(body))
	}
	return resp.Body, nil
}
