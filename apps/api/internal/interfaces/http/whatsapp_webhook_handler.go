package http

import (
	"context"
	"io"
	"net/http"
	"regexp"

	"company-brain/api/internal/application/whatsapp"
	"company-brain/api/internal/config"
	"company-brain/api/internal/shared/response"
)

// challengePattern is what Meta sends back for hub.challenge: a short opaque
// token. Refusing anything else keeps this public GET from reflecting
// arbitrary caller-controlled bytes.
var challengePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,256}$`)

// WhatsAppWebhookHandler receives the WhatsApp Business Cloud API webhook:
// the one-time GET verify-token handshake Meta performs when the webhook URL
// is first registered, and the POST delivery for every inbound message
// after. Built ahead of Meta Business verification per the founder's
// instruction — everything that doesn't require a live, verified WABA number
// is here; see whatsapp_webhook_handler_test.go for what's covered without
// one (verify handshake, signature rejection, payload parsing). The actual
// ingest routing (link vs. note vs. voice note) cannot be exercised without
// a real number and is explicitly unverified.
type WhatsAppWebhookHandler struct {
	cfg config.WhatsAppConfig
	svc *whatsapp.Service
}

func NewWhatsAppWebhookHandler(cfg config.WhatsAppConfig, svc *whatsapp.Service) *WhatsAppWebhookHandler {
	return &WhatsAppWebhookHandler{cfg: cfg, svc: svc}
}

func (h *WhatsAppWebhookHandler) configured() bool {
	return h.cfg.VerifyToken != "" && h.cfg.AccessToken != "" && h.cfg.PhoneNumberID != "" && h.cfg.AppSecret != ""
}

// Verify answers Meta's GET handshake: echo hub.challenge back only if
// hub.verify_token matches our configured secret, proving to Meta we're the
// intended receiver before it will deliver any real event to this URL.
func (h *WhatsAppWebhookHandler) Verify(w http.ResponseWriter, r *http.Request) {
	if !h.configured() {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	q := r.URL.Query()
	if q.Get("hub.mode") != "subscribe" || q.Get("hub.verify_token") != h.cfg.VerifyToken {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)
	challenge := q.Get("hub.challenge")
	if !challengePattern.MatchString(challenge) {
		return
	}
	_, _ = w.Write([]byte(challenge)) // #nosec G705 -- challenge is token-validated and the response is text/plain
}

// Webhook handles every inbound message delivery.
func (h *WhatsAppWebhookHandler) Webhook(w http.ResponseWriter, r *http.Request) {
	if !h.configured() {
		response.Error(w, http.StatusServiceUnavailable, "WHATSAPP_NOT_CONFIGURED", "WhatsApp integration is not configured on this deployment", nil)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "could not read request body", nil)
		return
	}

	if !whatsapp.VerifySignature(h.cfg.AppSecret, string(body), r.Header.Get("X-Hub-Signature-256")) {
		response.Error(w, http.StatusUnauthorized, "INVALID_SIGNATURE", "signature verification failed", nil)
		return
	}

	messages, err := whatsapp.ParseInboundMessages(body)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid webhook payload", nil)
		return
	}

	// Meta expects a fast 200; per-message routing (link-code check, capture,
	// transcription) can be slow and runs after the ack, same as Zoom's
	// recording.completed handling.
	go func() {
		ctx := context.Background()
		for _, m := range messages {
			h.svc.HandleInbound(ctx, m)
		}
	}()

	w.WriteHeader(http.StatusOK)
}
