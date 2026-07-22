package whatsapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestVerifySignature(t *testing.T) {
	secret := "app-secret"
	body := `{"entry":[]}`
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	valid := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	if !VerifySignature(secret, body, valid) {
		t.Fatal("expected a correctly computed signature to verify")
	}
	if VerifySignature(secret, body, "sha256=deadbeef") {
		t.Fatal("expected a wrong signature to fail verification")
	}
	if VerifySignature(secret, body+"tampered", valid) {
		t.Fatal("expected a tampered body to fail verification")
	}
	if VerifySignature("", body, valid) {
		t.Fatal("expected an empty secret to fail verification")
	}
	if VerifySignature(secret, body, "not-even-prefixed") {
		t.Fatal("expected a header missing the sha256= prefix to fail verification")
	}
}

func TestParseInboundMessages(t *testing.T) {
	body := []byte(`{
		"entry": [{
			"changes": [{
				"value": {
					"messages": [
						{"from": "15551234567", "type": "text", "text": {"body": "hello"}},
						{"from": "15551234567", "type": "audio", "audio": {"id": "media-123"}},
						{"from": "15551234567", "type": "image", "image": {"id": "ignored"}}
					]
				}
			}]
		}]
	}`)

	msgs, err := ParseInboundMessages(body)
	if err != nil {
		t.Fatalf("ParseInboundMessages() error = %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("expected 2 recognized messages (text + audio), got %d: %+v", len(msgs), msgs)
	}
	if msgs[0].Type != "text" || msgs[0].Text != "hello" || msgs[0].From != "15551234567" {
		t.Fatalf("unexpected text message: %+v", msgs[0])
	}
	if msgs[1].Type != "audio" || msgs[1].MediaID != "media-123" {
		t.Fatalf("unexpected audio message: %+v", msgs[1])
	}
}

func TestParseInboundMessages_InvalidJSON(t *testing.T) {
	if _, err := ParseInboundMessages([]byte("{not json")); err == nil {
		t.Fatal("expected an error for invalid JSON")
	}
}

func TestNormalizePhone(t *testing.T) {
	cases := map[string]string{
		"+1 (555) 123-4567": "15551234567",
		"15551234567":        "15551234567",
		"":                   "",
	}
	for in, want := range cases {
		if got := NormalizePhone(in); got != want {
			t.Errorf("NormalizePhone(%q) = %q, want %q", in, got, want)
		}
	}
}
