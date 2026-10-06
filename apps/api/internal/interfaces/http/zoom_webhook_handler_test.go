package http

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/application/meetings"
	"company-brain/api/internal/application/meetings/zoom"
	"company-brain/api/internal/config"
	"github.com/google/uuid"
)

func testZoomConfig() config.ZoomConfig {
	return config.ZoomConfig{
		AccountID:     "acct",
		ClientID:      "client",
		ClientSecret:  "secret",
		WebhookSecret: "webhook-secret-token",
	}
}

var linkedZoomOrg = uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")

// fakeZoomAccounts links one Zoom account ("acct-linked") to linkedZoomOrg.
type fakeZoomAccounts struct{}

func (fakeZoomAccounts) OrgForAccount(_ context.Context, accountID string) (uuid.UUID, error) {
	if accountID == "acct-linked" {
		return linkedZoomOrg, nil
	}
	return uuid.Nil, zoom.ErrAccountNotLinked
}
func (fakeZoomAccounts) AccountForOrg(_ context.Context, org uuid.UUID) (string, error) {
	if org == linkedZoomOrg {
		return "acct-linked", nil
	}
	return "", nil
}
func (fakeZoomAccounts) SetAccount(context.Context, uuid.UUID, string, uuid.UUID) error { return nil }

type ingestCall struct {
	org     uuid.UUID
	account string
}

func newZoomHandler(cfg config.ZoomConfig) (*ZoomWebhookHandler, chan ingestCall) {
	h := NewZoomWebhookHandler(cfg, meetings.NewService(nil, nil, nil))
	h.SetAccounts(fakeZoomAccounts{})
	calls := make(chan ingestCall, 4)
	h.SetRecordingIngester(func(_ context.Context, org uuid.UUID, p zoom.RecordingCompletedPayload, _ string) {
		calls <- ingestCall{org: org, account: p.AccountID}
	})
	return h, calls
}

func signedZoomRequest(cfg config.ZoomConfig, body string) *http.Request {
	timestamp := "1700000000"
	mac := hmac.New(sha256.New, []byte(cfg.WebhookSecret))
	mac.Write([]byte("v0:" + timestamp + ":" + body))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/integrations/zoom/webhook", bytes.NewBufferString(body))
	req.Header.Set("x-zm-request-timestamp", timestamp)
	req.Header.Set("x-zm-signature", "v0="+hex.EncodeToString(mac.Sum(nil)))
	return req
}

func TestZoomWebhook_UnconfiguredIsInert(t *testing.T) {
	h, _ := newZoomHandler(config.ZoomConfig{})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/integrations/zoom/webhook", bytes.NewBufferString(`{}`))
	rec := httptest.NewRecorder()

	h.Webhook(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when unconfigured, got %d", rec.Code)
	}
}

func TestZoomWebhook_URLValidationHandshake(t *testing.T) {
	cfg := testZoomConfig()
	h, _ := newZoomHandler(cfg)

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
	h, _ := newZoomHandler(testZoomConfig())

	body := `{"event":"recording.completed","payload":{"account_id":"acct-linked","object":{"uuid":"x","recording_files":[]}}}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/integrations/zoom/webhook", bytes.NewBufferString(body))
	req.Header.Set("x-zm-request-timestamp", "1700000000")
	req.Header.Set("x-zm-signature", "v0=not-a-real-signature")
	rec := httptest.NewRecorder()

	h.Webhook(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for a bad signature, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestZoomWebhook_LinkedAccountRoutesToItsWorkspace(t *testing.T) {
	cfg := testZoomConfig()
	h, calls := newZoomHandler(cfg)

	body := `{"event":"recording.completed","payload":{"account_id":"acct-linked","object":{"uuid":"x","recording_files":[]}}}`
	rec := httptest.NewRecorder()
	h.Webhook(rec, signedZoomRequest(cfg, body))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for a linked account, got %d: %s", rec.Code, rec.Body.String())
	}
	select {
	case c := <-calls:
		if c.org != linkedZoomOrg || c.account != "acct-linked" {
			t.Fatalf("routed to %v (account %q), want %v", c.org, c.account, linkedZoomOrg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("recording was not ingested")
	}
}

func TestZoomWebhook_UnlinkedAccountIsRejected(t *testing.T) {
	cfg := testZoomConfig()
	h, calls := newZoomHandler(cfg)

	body := `{"event":"recording.completed","payload":{"account_id":"acct-stranger","object":{"uuid":"x","recording_files":[]}}}`
	rec := httptest.NewRecorder()
	h.Webhook(rec, signedZoomRequest(cfg, body))

	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "ZOOM_ACCOUNT_NOT_LINKED") {
		t.Fatalf("expected 404 ZOOM_ACCOUNT_NOT_LINKED, got %d: %s", rec.Code, rec.Body.String())
	}
	select {
	case c := <-calls:
		t.Fatalf("an unlinked account's recording was ingested into %v", c.org)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestZoomWebhook_MissingAccountIDIsRejected(t *testing.T) {
	cfg := testZoomConfig()
	h, _ := newZoomHandler(cfg)
	body := `{"event":"recording.completed","payload":{"object":{"uuid":"x","recording_files":[]}}}`
	rec := httptest.NewRecorder()
	h.Webhook(rec, signedZoomRequest(cfg, body))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 without account_id, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestZoomWebhook_NoAccountStoreIsInert(t *testing.T) {
	h := NewZoomWebhookHandler(testZoomConfig(), meetings.NewService(nil, nil, nil))
	rec := httptest.NewRecorder()
	h.Webhook(rec, httptest.NewRequest(http.MethodPost, "/api/v1/integrations/zoom/webhook", bytes.NewBufferString(`{}`)))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 without an account store, got %d", rec.Code)
	}
}

func TestZoomWebhook_AcceptsValidSignature(t *testing.T) {
	cfg := testZoomConfig()
	h, _ := newZoomHandler(cfg)

	body := `{"event":"recording.completed","payload":{"account_id":"acct-linked","object":{"uuid":"x","recording_files":[]}}}`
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
