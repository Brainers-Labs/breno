package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

const graphAPIBase = "https://graph.facebook.com/v20.0"

// Client talks to Meta's WhatsApp Cloud API: downloading inbound media and
// sending the link-confirmation reply. Both actions need the same bearer
// access token; sending additionally needs the phone number id the message
// is sent "from" (the bot's own number, as Meta's Graph API identifies it).
type Client struct {
	PhoneNumberID string
	AccessToken   string
	HTTPClient    *http.Client
}

func NewClient(phoneNumberID, accessToken string) *Client {
	return &Client{PhoneNumberID: phoneNumberID, AccessToken: accessToken, HTTPClient: http.DefaultClient}
}

type mediaMeta struct {
	URL string `json:"url"`
}

// MediaURL resolves a media id (from an inbound audio message) to its
// short-lived download URL — Cloud API media is never addressed by a stable
// URL, only by id.
func (c *Client) MediaURL(ctx context.Context, mediaID string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/%s", graphAPIBase, mediaID), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.AccessToken)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("whatsapp media lookup failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<10))
		return "", fmt.Errorf("whatsapp media lookup failed: status %d: %s", resp.StatusCode, string(body))
	}
	var m mediaMeta
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return "", fmt.Errorf("whatsapp media lookup decode: %w", err)
	}
	if m.URL == "" {
		return "", fmt.Errorf("whatsapp media lookup returned no url")
	}
	return m.URL, nil
}

// DownloadMedia streams a media file's bytes — still bearer-authenticated,
// the resolved URL is not itself public.
func (c *Client) DownloadMedia(ctx context.Context, mediaURL string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mediaURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.AccessToken)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("whatsapp media download failed: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<10))
		return nil, fmt.Errorf("whatsapp media download failed: status %d: %s", resp.StatusCode, string(body))
	}
	return resp.Body, nil
}

// SendText sends a plain-text WhatsApp message — used only for the one-time
// link-confirmation reply, not a general notification channel.
func (c *Client) SendText(ctx context.Context, to, text string) error {
	payload, _ := json.Marshal(map[string]any{
		"messaging_product": "whatsapp",
		"to":                to,
		"type":              "text",
		"text":              map[string]string{"body": text},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("%s/%s/messages", graphAPIBase, c.PhoneNumberID), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.AccessToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("whatsapp send message failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<10))
		return fmt.Errorf("whatsapp send message failed: status %d: %s", resp.StatusCode, string(body))
	}
	return nil
}
