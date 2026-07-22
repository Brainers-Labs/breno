package whatsapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
)

// VerifySignature checks the X-Hub-Signature-256 header Meta sends on every
// webhook POST: HMAC-SHA256 of the raw body, keyed with the app secret,
// formatted "sha256=<hex>". This is the standard Meta Graph API webhook
// contract, the same one Instagram/Messenger webhooks use.
func VerifySignature(appSecret, rawBody, signatureHeader string) bool {
	const prefix = "sha256="
	if appSecret == "" || !strings.HasPrefix(signatureHeader, prefix) {
		return false
	}
	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write([]byte(rawBody))
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(strings.TrimPrefix(signatureHeader, prefix)))
}

// webhookPayload mirrors the Cloud API's messages webhook shape: an entry
// per WhatsApp Business Account, changes per subscribed field, and the
// messages themselves nested under "value". Only the fields capture needs
// are modeled — everything else (contacts, statuses, metadata) is dropped.
type webhookPayload struct {
	Entry []struct {
		Changes []struct {
			Value struct {
				Messages []struct {
					From string `json:"from"`
					Type string `json:"type"`
					Text *struct {
						Body string `json:"body"`
					} `json:"text,omitempty"`
					Audio *struct {
						ID string `json:"id"`
					} `json:"audio,omitempty"`
				} `json:"messages"`
			} `json:"value"`
		} `json:"changes"`
	} `json:"entry"`
}

// ParseInboundMessages flattens a webhook POST body down to the messages
// this integration acts on. Non-text/audio message types (images, stickers,
// reactions, delivery-status callbacks with no "messages" field at all) are
// silently skipped — G3 scopes capture to links, voice notes and text.
func ParseInboundMessages(rawBody []byte) ([]InboundMessage, error) {
	var p webhookPayload
	if err := json.Unmarshal(rawBody, &p); err != nil {
		return nil, err
	}
	var out []InboundMessage
	for _, entry := range p.Entry {
		for _, change := range entry.Changes {
			for _, m := range change.Value.Messages {
				switch m.Type {
				case "text":
					if m.Text != nil {
						out = append(out, InboundMessage{From: m.From, Type: "text", Text: m.Text.Body})
					}
				case "audio":
					if m.Audio != nil {
						out = append(out, InboundMessage{From: m.From, Type: "audio", MediaID: m.Audio.ID})
					}
				}
			}
		}
	}
	return out, nil
}
