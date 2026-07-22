package http

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/application/whatsapp"
	"company-brain/api/internal/config"
)

func testWhatsAppConfig() config.WhatsAppConfig {
	return config.WhatsAppConfig{
		VerifyToken:   "verify-me",
		AccessToken:   "access-token",
		PhoneNumberID: "1234567890",
		AppSecret:     "app-secret",
	}
}

func newWhatsAppWebhookHandler(cfg config.WhatsAppConfig) *WhatsAppWebhookHandler {
	return NewWhatsAppWebhookHandler(cfg, whatsapp.NewService(nil, nil, nil, nil))
}

func TestWhatsAppVerify_Unconfigured(t *testing.T) {
	h := newWhatsAppWebhookHandler(config.WhatsAppConfig{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/whatsapp/webhook", nil)
	rec := httptest.NewRecorder()

	h.Verify(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when unconfigured, got %d", rec.Code)
	}
}

func TestWhatsAppVerify_CorrectToken(t *testing.T) {
	h := newWhatsAppWebhookHandler(testWhatsAppConfig())
	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/integrations/whatsapp/webhook?hub.mode=subscribe&hub.verify_token=verify-me&hub.challenge=echo-this", nil)
	rec := httptest.NewRecorder()

	h.Verify(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for a correct verify token, got %d", rec.Code)
	}
	if rec.Body.String() != "echo-this" {
		t.Fatalf("expected the challenge echoed back, got %q", rec.Body.String())
	}
}

func TestWhatsAppVerify_WrongToken(t *testing.T) {
	h := newWhatsAppWebhookHandler(testWhatsAppConfig())
	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/integrations/whatsapp/webhook?hub.mode=subscribe&hub.verify_token=wrong&hub.challenge=echo-this", nil)
	rec := httptest.NewRecorder()

	h.Verify(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for a wrong verify token, got %d", rec.Code)
	}
}

func TestWhatsAppWebhook_RejectsBadSignature(t *testing.T) {
	h := newWhatsAppWebhookHandler(testWhatsAppConfig())
	body := `{"entry":[]}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/integrations/whatsapp/webhook", bytes.NewBufferString(body))
	req.Header.Set("X-Hub-Signature-256", "sha256=not-a-real-signature")
	rec := httptest.NewRecorder()

	h.Webhook(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for a bad signature, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestWhatsAppWebhook_AcceptsValidSignature(t *testing.T) {
	cfg := testWhatsAppConfig()
	h := newWhatsAppWebhookHandler(cfg)
	body := `{"entry":[]}`
	mac := hmac.New(sha256.New, []byte(cfg.AppSecret))
	mac.Write([]byte(body))
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/integrations/whatsapp/webhook", bytes.NewBufferString(body))
	req.Header.Set("X-Hub-Signature-256", sig)
	rec := httptest.NewRecorder()

	h.Webhook(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for a validly signed event, got %d: %s", rec.Code, rec.Body.String())
	}
}
