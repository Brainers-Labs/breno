package webhooks

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strconv"
	"testing"
	"time"
)

func testController() *WebhookController {
	return &WebhookController{log: slog.Default()}
}

func sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestVerifySignature_ValidSignature(t *testing.T) {
	t.Setenv("WEBHOOK_SECRET_ZENDESK", "server-side-secret")
	c := testController()
	body := []byte(`{"event":"message"}`)
	headers := map[string]string{"X-Signature": sign("server-side-secret", body)}

	if err := c.verifySignature("zendesk", headers, body); err != nil {
		t.Fatalf("expected valid signature to pass, got: %v", err)
	}
}

func TestVerifySignature_RejectsWrongSignature(t *testing.T) {
	t.Setenv("WEBHOOK_SECRET_ZENDESK", "server-side-secret")
	c := testController()
	body := []byte(`{"event":"message"}`)
	headers := map[string]string{"X-Signature": sign("attacker-secret", body)}

	if err := c.verifySignature("zendesk", headers, body); err == nil {
		t.Fatal("expected signature from wrong secret to be rejected")
	}
}

func TestVerifySignature_IgnoresCallerSuppliedSecret(t *testing.T) {
	// The old implementation read the secret from X-Webhook-Secret, letting
	// callers self-sign payloads. That header must be ignored now.
	t.Setenv("WEBHOOK_SECRET_ZENDESK", "server-side-secret")
	c := testController()
	body := []byte(`{"event":"message"}`)
	headers := map[string]string{
		"X-Webhook-Secret": "attacker-secret",
		"X-Signature":      sign("attacker-secret", body),
	}

	if err := c.verifySignature("zendesk", headers, body); err == nil {
		t.Fatal("expected self-signed payload to be rejected")
	}
}

func TestVerifySignature_RejectsUnsignedOutsideDevelopment(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	c := testController()

	if err := c.verifySignature("zendesk", map[string]string{}, []byte(`{}`)); err == nil {
		t.Fatal("expected unsigned webhook to be rejected outside development")
	}
}

func TestVerifySignature_AllowsUnsignedInDevelopment(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	c := testController()

	if err := c.verifySignature("zendesk", map[string]string{}, []byte(`{}`)); err != nil {
		t.Fatalf("expected dev-mode unsigned webhook to pass, got: %v", err)
	}
}

func TestCheckReplayWindow_RejectsOldEvents(t *testing.T) {
	c := testController()
	old := strconv.FormatInt(time.Now().Add(-10*time.Minute).Unix(), 10)

	if err := c.checkReplayWindow(map[string]string{"X-Timestamp": old}); err == nil {
		t.Fatal("expected event older than replay window to be rejected")
	}
}

func TestCheckReplayWindow_AcceptsFreshEvents(t *testing.T) {
	c := testController()
	fresh := fmt.Sprintf("%d", time.Now().Unix())

	if err := c.checkReplayWindow(map[string]string{"X-Timestamp": fresh}); err != nil {
		t.Fatalf("expected fresh event to pass, got: %v", err)
	}
}
