package http

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/application/meetings"
	"company-brain/api/internal/config"
)

func testZoomConfig() config.ZoomConfig {
	return config.ZoomConfig{
		AccountID:     "acct",
		ClientID:      "client",
		ClientSecret:  "secret",
		WebhookSecret: "webhook-secret-token",
		MeetingOrgID:  "550e8400-e29b-41d4-a716-446655440000",
	}
}

func newZoomHandler(cfg config.ZoomConfig) *ZoomWebhookHandler {
	return NewZoomWebhookHandler(cfg, meetings.NewService(nil, nil, nil))
}

func TestZoomWebhook_UnconfiguredIsInert(t *testing.T) {
	h := newZoomHandler(config.ZoomConfig{})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/integrations/zoom/webhook", bytes.NewBufferString(`{}`))
	rec := httptest.NewRecorder()

	h.Webhook(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when unconfigured, got %d", rec.Code)
	}
}

func TestZoomWebhook_URLValidationHandshake(t *testing.T) {
	cfg := testZoomConfig()
	h := newZoomHandler(cfg)

	body := `{"event":"endpoint.url_validation","payload":{"plainToken":"abc123"}}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/integrations/zoom/webhook", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()

	h.Webhook(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for url_validation, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Data struct {
			PlainToken     string `json:"plainToken"`
			EncryptedToken string `json:"encryptedToken"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("could not decode response: %v (%s)", err, rec.Body.String())
	}
	if resp.Data.PlainToken != "abc123" {
		t.Fatalf("expected plainToken echoed back, got %q", resp.Data.PlainToken)
	}

	mac := hmac.New(sha256.New, []byte(cfg.WebhookSecret))
	mac.Write([]byte("abc123"))
	want := hex.EncodeToString(mac.Sum(nil))
	if resp.Data.EncryptedToken != want {
		t.Fatalf("encryptedToken = %q, want %q", resp.Data.EncryptedToken, want)
	}
}

func TestZoomWebhook_RejectsBadSignature(t *testing.T) {
	h := newZoomHandler(testZoomConfig())

	body := `{"event":"recording.completed","payload":{"object":{"uuid":"x","recording_files":[]}}}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/integrations/zoom/webhook", bytes.NewBufferString(body))
	req.Header.Set("x-zm-request-timestamp", "1700000000")
	req.Header.Set("x-zm-signature", "v0=not-a-real-signature")
	rec := httptest.NewRecorder()

	h.Webhook(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for a bad signature, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestZoomWebhook_AcceptsValidSignature(t *testing.T) {
	cfg := testZoomConfig()
	h := newZoomHandler(cfg)

	body := `{"event":"recording.completed","payload":{"object":{"uuid":"x","recording_files":[]}}}`
	timestamp := "1700000000"
	message := "v0:" + timestamp + ":" + body
	mac := hmac.New(sha256.New, []byte(cfg.WebhookSecret))
	mac.Write([]byte(message))
	sig := "v0=" + hex.EncodeToString(mac.Sum(nil))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/integrations/zoom/webhook", bytes.NewBufferString(body))
	req.Header.Set("x-zm-request-timestamp", timestamp)
	req.Header.Set("x-zm-signature", sig)
	rec := httptest.NewRecorder()

	h.Webhook(rec, req)

	// The download/ingest itself runs in a background goroutine (fire-and-
	// forget, matching a webhook's need to ack fast); this only asserts the
	// synchronous part — signature verification passed and Zoom got its 200.
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for a validly signed event, got %d: %s", rec.Code, rec.Body.String())
	}
}
