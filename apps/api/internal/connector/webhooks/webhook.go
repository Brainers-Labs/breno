package webhooks

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"company-brain/api/internal/connector/application"
	"company-brain/api/internal/connector/domain"
	"company-brain/api/internal/observability/metrics"
	"github.com/google/uuid"
)

const replayWindowSeconds = 300 // 5 minutes

// WebhookController receives, validates, and dispatches incoming webhook events.
type WebhookController struct {
	registry *application.ConnectorRegistry
	repo     domain.ConnectorRepository
	bus      *application.EventBus
	log      *slog.Logger
}

// NewWebhookController creates a new webhook controller.
func NewWebhookController(
	registry *application.ConnectorRegistry,
	repo domain.ConnectorRepository,
	bus *application.EventBus,
	log *slog.Logger,
) *WebhookController {
	return &WebhookController{
		registry: registry,
		repo:     repo,
		bus:      bus,
		log:      log,
	}
}

// HandleWebhookRequest processes an incoming webhook payload for the given provider.
// It performs signature verification, replay-attack prevention, and idempotency checks.
func (c *WebhookController) HandleWebhookRequest(
	ctx context.Context,
	providerName string,
	headers map[string]string,
	rawBody []byte,
) (*domain.WebhookResult, error) {
	// 1. Verify signature
	if err := c.verifySignature(providerName, headers, rawBody); err != nil {
		metrics.CountWebhook(providerName, "rejected")
		return nil, fmt.Errorf("webhook: signature verification failed: %w", err)
	}

	// 2. Replay attack prevention using event timestamp
	if err := c.checkReplayWindow(headers); err != nil {
		metrics.CountWebhook(providerName, "rejected")
		return nil, err
	}

	// 3. Derive idempotency key from provider + event ID header
	eventID := headers["X-Event-ID"]
	if eventID == "" {
		eventID = uuid.NewString()
	}
	idempotencyKey := fmt.Sprintf("%s:%s", providerName, eventID)

	// 4. Check for duplicate delivery
	existing, _ := c.repo.GetWebhookEvent(ctx, idempotencyKey)
	if existing != nil && existing.Processed {
		c.log.Info("webhook: duplicate event discarded", "key", idempotencyKey)
		metrics.CountWebhook(providerName, "duplicate")
		return &domain.WebhookResult{Acknowledged: true, EventType: "duplicate"}, nil
	}

	// 5. Persist event
	event := &domain.WebhookEvent{
		ID:              uuid.NewString(),
		ProviderName:    providerName,
		ExternalEventID: eventID,
		IdempotencyKey:  idempotencyKey,
		Processed:       false,
		Payload:         rawBody,
		CreatedAt:       time.Now(),
	}
	if err := c.repo.SaveWebhookEvent(ctx, event); err != nil {
		return nil, fmt.Errorf("webhook: failed to persist event: %w", err)
	}

	// 6. Resolve provider and dispatch
	provider, err := c.registry.Resolve(providerName)
	if err != nil {
		return nil, fmt.Errorf("webhook: provider not found: %w", err)
	}

	result, err := provider.HandleWebhook(ctx, event)
	if err != nil {
		return nil, fmt.Errorf("webhook: handler failed: %w", err)
	}

	// 7. Mark processed
	_ = c.repo.MarkWebhookProcessed(ctx, event.ID)
	metrics.CountWebhook(providerName, "accepted")

	c.bus.Publish(application.Event{
		Type:    application.EventWebhookReceived,
		OrgID:   "",
		Payload: map[string]interface{}{"provider": providerName, "event_id": eventID},
	})

	return result, nil
}

// verifySignature performs HMAC-SHA256 verification against the provider's
// server-side secret (WEBHOOK_SECRET_<PROVIDER> env var). The secret must
// never come from the request itself — a caller-supplied secret lets an
// attacker sign their own payloads. Unsigned webhooks are only accepted in
// development.
func (c *WebhookController) verifySignature(provider string, headers map[string]string, body []byte) error {
	envKey := "WEBHOOK_SECRET_" + strings.ToUpper(strings.ReplaceAll(provider, "-", "_"))
	secret := os.Getenv(envKey)
	if secret == "" {
		if os.Getenv("APP_ENV") == "development" {
			c.log.Warn("webhook: no secret configured, accepting unsigned event (development only)", "provider", provider)
			return nil
		}
		return fmt.Errorf("no webhook secret configured for provider %q (set %s)", provider, envKey)
	}

	signature := headers["X-Signature"]
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	if !hmac.Equal([]byte(signature), []byte(expected)) {
		return fmt.Errorf("signature mismatch for provider %q", provider)
	}
	return nil
}

// checkReplayWindow rejects events with timestamps older than the replay window.
func (c *WebhookController) checkReplayWindow(headers map[string]string) error {
	tsStr := headers["X-Timestamp"]
	if tsStr == "" {
		return nil // no timestamp header; skip replay check
	}
	ts, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil {
		return nil
	}
	age := time.Since(time.Unix(ts, 0)).Seconds()
	if age > replayWindowSeconds {
		return fmt.Errorf("webhook: event timestamp too old (%.0fs > %ds replay window)", age, replayWindowSeconds)
	}
	return nil
}

// ExtractJSONPayload is a helper that unmarshal the raw body into a generic map.
func ExtractJSONPayload(raw []byte) (map[string]interface{}, error) {
	var out map[string]interface{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ParseSlackChallenge handles the Slack URL verification handshake.
func ParseSlackChallenge(raw []byte) (challenge string, isChallenge bool) {
	var payload map[string]interface{}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", false
	}
	t, _ := payload["type"].(string)
	if strings.EqualFold(t, "url_verification") {
		ch, _ := payload["challenge"].(string)
		return ch, true
	}
	return "", false
}
