package webhooks

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"company-brain/api/internal/connector/application"
	"company-brain/api/internal/connector/domain"
	"company-brain/api/internal/connector/infrastructure"
	"company-brain/api/internal/observability/metrics"
	"github.com/google/uuid"
)

const replayWindowSeconds = 300 // 5 minutes

// RouteFinder maps a provider's webhook routing keys to connections
// (infrastructure.PGQueue).
type RouteFinder interface {
	Routes(ctx context.Context, provider string, keys []string) ([]infrastructure.Route, error)
}

// SyncEnqueuer queues a sync (application.SyncEngine).
type SyncEnqueuer interface {
	Enqueue(ctx context.Context, req application.EnqueueRequest) (*domain.SyncJob, error)
}

// WebhookController receives, validates, and dispatches incoming webhook events.
//
// Slack (Events API) and GitHub deliveries are verified with the provider's
// own scheme — Slack's v0 signing secret with a timestamp window, GitHub's
// X-Hub-Signature-256 — mapped to the connections they belong to (Slack team
// id, GitHub repository/installation) and turned into a debounced
// incremental sync of each. Other providers keep the generic X-Signature
// path.
type WebhookController struct {
	registry *application.ConnectorRegistry
	repo     domain.ConnectorRepository
	bus      *application.EventBus
	log      *slog.Logger

	routes   RouteFinder
	enqueue  SyncEnqueuer
	debounce time.Duration
	now      func() time.Time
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
		now:      time.Now,
	}
}

// SetSyncRouting lets Slack/GitHub events queue syncs of the connections
// they belong to, debounced (a burst of events becomes one sync).
func (c *WebhookController) SetSyncRouting(routes RouteFinder, enqueue SyncEnqueuer, debounce time.Duration, _ func()) {
	c.routes, c.enqueue, c.debounce = routes, enqueue, debounce
}

// header reads a header case-insensitively.
func header(h map[string]string, name string) string {
	if v, ok := h[name]; ok {
		return v
	}
	for k, v := range h {
		if strings.EqualFold(k, name) {
			return v
		}
	}
	return ""
}

// HandleWebhookRequest processes an incoming webhook payload for the given provider.
// It performs signature verification, replay-attack prevention, and idempotency checks.
func (c *WebhookController) HandleWebhookRequest(
	ctx context.Context,
	providerName string,
	headers map[string]string,
	rawBody []byte,
) (*domain.WebhookResult, error) {
	switch providerName {
	case "slack":
		return c.handleSlack(ctx, headers, rawBody)
	case "github":
		return c.handleGitHub(ctx, headers, rawBody)
	}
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

	c.publish(providerName, eventID)
	return result, nil
}

func (c *WebhookController) publish(provider, eventID string) {
	if c.bus != nil {
		c.bus.Publish(application.Event{
			Type:    application.EventWebhookReceived,
			OrgID:   "",
			Payload: map[string]interface{}{"provider": provider, "event_id": eventID},
		})
	}
}

// ErrWebhookRejected: the delivery failed verification.
var ErrWebhookRejected = errors.New("webhook: rejected")

func secretFor(primary, fallback string) string {
	if v := os.Getenv(primary); v != "" {
		return v
	}
	return os.Getenv(fallback)
}

// VerifySlack checks a Slack request signature (v0): HMAC-SHA256 of
// "v0:<timestamp>:<body>" with the app's signing secret, and a timestamp
// within five minutes (replay protection).
func VerifySlack(secret string, headers map[string]string, body []byte, now time.Time) error {
	if secret == "" {
		return fmt.Errorf("%w: no Slack signing secret configured (SLACK_SIGNING_SECRET)", ErrWebhookRejected)
	}
	ts := header(headers, "X-Slack-Request-Timestamp")
	sig := header(headers, "X-Slack-Signature")
	if ts == "" || sig == "" {
		return fmt.Errorf("%w: missing Slack signature headers", ErrWebhookRejected)
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return fmt.Errorf("%w: bad Slack timestamp", ErrWebhookRejected)
	}
	if math.Abs(now.Sub(time.Unix(sec, 0)).Seconds()) > replayWindowSeconds {
		return fmt.Errorf("%w: Slack timestamp outside the %ds window", ErrWebhookRejected, replayWindowSeconds)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("v0:" + ts + ":"))
	mac.Write(body)
	expected := "v0=" + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(sig), []byte(expected)) {
		return fmt.Errorf("%w: Slack signature mismatch", ErrWebhookRejected)
	}
	return nil
}

// VerifyGitHub checks X-Hub-Signature-256: "sha256=" + HMAC-SHA256 of the
// body with the webhook secret.
func VerifyGitHub(secret string, headers map[string]string, body []byte) error {
	if secret == "" {
		return fmt.Errorf("%w: no GitHub webhook secret configured (GITHUB_WEBHOOK_SECRET)", ErrWebhookRejected)
	}
	sig := header(headers, "X-Hub-Signature-256")
	if !strings.HasPrefix(sig, "sha256=") {
		return fmt.Errorf("%w: missing X-Hub-Signature-256", ErrWebhookRejected)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(sig), []byte(expected)) {
		return fmt.Errorf("%w: GitHub signature mismatch", ErrWebhookRejected)
	}
	return nil
}

// slackEnvelope is the part of an Events API delivery used for routing.
type slackEnvelope struct {
	Type           string `json:"type"`
	Challenge      string `json:"challenge"`
	TeamID         string `json:"team_id"`
	EventID        string `json:"event_id"`
	Authorizations []struct {
		TeamID string `json:"team_id"`
	} `json:"authorizations"`
	Event struct {
		Type string `json:"type"`
	} `json:"event"`
}

func (c *WebhookController) handleSlack(ctx context.Context, headers map[string]string, body []byte) (*domain.WebhookResult, error) {
	if err := VerifySlack(secretFor("SLACK_SIGNING_SECRET", "WEBHOOK_SECRET_SLACK"), headers, body, c.now()); err != nil {
		metrics.CountWebhook("slack", "rejected")
		return nil, err
	}
	var env slackEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		metrics.CountWebhook("slack", "rejected")
		return nil, fmt.Errorf("%w: malformed Slack payload", ErrWebhookRejected)
	}
	if env.Type == "url_verification" {
		metrics.CountWebhook("slack", "accepted")
		return &domain.WebhookResult{Acknowledged: true, EventType: "url_verification", Challenge: env.Challenge}, nil
	}
	if env.Type != "event_callback" {
		metrics.CountWebhook("slack", "ignored")
		return &domain.WebhookResult{Acknowledged: true, EventType: env.Type}, nil
	}
	teams := map[string]bool{}
	if env.TeamID != "" {
		teams[env.TeamID] = true
	}
	for _, a := range env.Authorizations {
		if a.TeamID != "" {
			teams[a.TeamID] = true
		}
	}
	keys := make([]string, 0, len(teams))
	for t := range teams {
		keys = append(keys, "team:"+t)
	}
	eventID := env.EventID
	if eventID == "" {
		eventID = header(headers, "X-Slack-Request-Timestamp") + ":" + hex.EncodeToString(sha(body)[:8])
	}
	return c.route(ctx, "slack", "slack:"+eventID, env.Event.Type, keys, map[string]any{"type": env.Event.Type, "team_id": env.TeamID})
}

// githubEnvelope is the part of a GitHub delivery used for routing.
type githubEnvelope struct {
	Repository *struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	Installation *struct {
		ID int64 `json:"id"`
	} `json:"installation"`
}

// githubSyncEvents are deliveries that change what Breno syncs from a
// repository (README/commits, issues and their comments).
var githubSyncEvents = map[string]bool{
	"push": true, "issues": true, "issue_comment": true, "pull_request": true, "release": true,
	"create": true, "delete": true, "repository": true, "label": true, "milestone": true,
}

func (c *WebhookController) handleGitHub(ctx context.Context, headers map[string]string, body []byte) (*domain.WebhookResult, error) {
	if err := VerifyGitHub(secretFor("GITHUB_WEBHOOK_SECRET", "WEBHOOK_SECRET_GITHUB"), headers, body); err != nil {
		metrics.CountWebhook("github", "rejected")
		return nil, err
	}
	event := header(headers, "X-GitHub-Event")
	if event == "ping" || !githubSyncEvents[event] {
		metrics.CountWebhook("github", "ignored")
		return &domain.WebhookResult{Acknowledged: true, EventType: event}, nil
	}
	var env githubEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		metrics.CountWebhook("github", "rejected")
		return nil, fmt.Errorf("%w: malformed GitHub payload", ErrWebhookRejected)
	}
	var keys []string
	repo := ""
	if env.Repository != nil && env.Repository.FullName != "" {
		repo = strings.ToLower(env.Repository.FullName)
		keys = append(keys, "repo:"+repo)
	}
	if env.Installation != nil && env.Installation.ID != 0 {
		keys = append(keys, fmt.Sprintf("installation:%d", env.Installation.ID))
	}
	delivery := header(headers, "X-GitHub-Delivery")
	if delivery == "" {
		delivery = hex.EncodeToString(sha(body)[:12])
	}
	return c.route(ctx, "github", "github:"+delivery, event, keys, map[string]any{"event": event, "repository": repo})
}

func sha(b []byte) []byte {
	s := sha256.Sum256(b)
	return s[:]
}

// route records the delivery once (idempotency) and queues a debounced
// incremental sync of every connection it maps to. A delivery that maps to
// no connection is acknowledged (so the provider doesn't retry it) and
// counted as unmapped — nothing is claimed that wasn't done.
func (c *WebhookController) route(ctx context.Context, provider, idempotencyKey, eventType string, keys []string, summary map[string]any) (*domain.WebhookResult, error) {
	res := &domain.WebhookResult{Acknowledged: true, EventType: eventType}
	if c.repo != nil {
		if existing, err := c.repo.GetWebhookEvent(ctx, idempotencyKey); err == nil && existing != nil && existing.ID != "" {
			metrics.CountWebhook(provider, "duplicate")
			res.EventType = "duplicate"
			return res, nil
		}
		// Only a routing summary is kept — never the message or issue text.
		payload, _ := json.Marshal(summary)
		ev := &domain.WebhookEvent{
			ID: uuid.NewString(), ProviderName: provider, ExternalEventID: strings.TrimPrefix(idempotencyKey, provider+":"),
			IdempotencyKey: idempotencyKey, Payload: payload, CreatedAt: c.now(),
		}
		if err := c.repo.SaveWebhookEvent(ctx, ev); err != nil {
			return nil, fmt.Errorf("webhook: failed to persist event: %w", err)
		}
		defer func() { _ = c.repo.MarkWebhookProcessed(ctx, ev.ID) }()
	}
	if c.routes == nil || c.enqueue == nil || len(keys) == 0 {
		metrics.CountWebhook(provider, "unmapped")
		return res, nil
	}
	conns, err := c.routes.Routes(ctx, provider, keys)
	if err != nil {
		return nil, fmt.Errorf("webhook: map event to connections: %w", err)
	}
	res.Connections = len(conns)
	for _, r := range conns {
		if _, err := c.enqueue.Enqueue(ctx, application.EnqueueRequest{
			OrgID: r.OrgID, ConnectorID: r.ConnectorID, Trigger: domain.TriggerWebhook, Delay: c.debounce,
		}); err != nil {
			c.log.Warn("webhook: sync not queued", "provider", provider, "connector_id", r.ConnectorID, "error", err)
			continue
		}
		res.SyncsQueued++
	}
	if len(conns) == 0 {
		metrics.CountWebhook(provider, "unmapped")
	} else {
		metrics.CountWebhook(provider, "accepted")
		metrics.CountSyncEnqueued(string(domain.TriggerWebhook), res.SyncsQueued)
	}
	c.publish(provider, idempotencyKey)
	return res, nil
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
