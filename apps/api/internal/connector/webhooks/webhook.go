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

// ItemApplier applies a provider-reported change to ONE content item
// (application.SyncEngine). It exists for the events that carry a single
// message: a Slack message_deleted or message_changed names one message, and
// queueing a sync of the whole object kind instead would re-read the entire
// channel — which for a deletion cannot work at all, because a deleted
// message is not in the history the sync reads.
type ItemApplier interface {
	ApplyItemChange(ctx context.Context, orgID, connectorID string, item domain.SourceItem) error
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
	items    ItemApplier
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

// SetItemApplier lets single-message events (Slack message_deleted and
// message_changed) be applied to the one item they name. Without it those
// events fall back to queueing an ordinary sync.
func (c *WebhookController) SetItemApplier(a ItemApplier) { c.items = a }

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
	Event slackEvent `json:"event"`
}

// slackEvent is a Slack message event. Which fields are set depends on the
// event: a plain message carries ts/text/user, message_changed carries the
// new message under Message and the old one under PreviousMessage, and
// message_deleted names the message that went away in DeletedTS.
type slackEvent struct {
	Type      string `json:"type"`
	Channel   string `json:"channel"`
	TS        string `json:"ts"`
	DeletedTS string `json:"deleted_ts"`
	// Subtype is set on the *event* for message_changed / message_deleted
	// (the envelope's type stays "message").
	Subtype   string          `json:"subtype"`
	Hidden    bool            `json:"hidden"`
	Message   *slackEventBody `json:"message"`
	Previous  *slackEventBody `json:"previous_message"`
	EventTeam string          `json:"team"`
}

type slackEventBody struct {
	TS       string `json:"ts"`
	Text     string `json:"text"`
	User     string `json:"user"`
	ThreadTS string `json:"thread_ts"`
	Subtype  string `json:"subtype"`
	Edited   *struct {
		TS string `json:"ts"`
	} `json:"edited"`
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
	// An edit or a deletion arrives as a "message" event carrying a subtype;
	// the subtype is the only thing that says what actually happened.
	eventType := env.Event.Type
	if env.Event.Subtype != "" {
		eventType = env.Event.Type + "." + env.Event.Subtype
	}
	summary := map[string]any{"type": eventType, "team_id": env.TeamID}
	// These events name exactly one message. Applying that one change is both
	// cheaper and the only thing that works: a deleted message is absent from
	// the history an ordinary sync reads, so queueing a sync would tombstone
	// nothing while spending a full channel walk.
	if item, ok := slackItemChange(env.Event); ok && c.items != nil {
		return c.applyItem(ctx, "slack", "slack:"+eventID, eventType, keys, summary, item)
	}
	return c.route(ctx, "slack", "slack:"+eventID, eventType, keys, summary)
}

// slackItemChange turns a message_changed or message_deleted event into the
// single item change it describes; ok is false for every other event.
func slackItemChange(e slackEvent) (domain.SourceItem, bool) {
	switch e.Subtype {
	case "message_deleted":
		// deleted_ts is the message that went away; ts is the message the
		// event hangs off (for a thread reply, the thread's parent), so
		// deleted_ts wins and ts is only a fallback.
		ts := e.DeletedTS
		if ts == "" {
			ts = e.TS
		}
		if e.Channel == "" || ts == "" {
			return domain.SourceItem{}, false
		}
		return domain.SourceItem{ExternalID: slackExternalID(e.Channel, ts), ObjectType: "messages", Deleted: true}, true
	case "message_changed":
		if e.Message == nil || e.Channel == "" || e.Message.TS == "" {
			return domain.SourceItem{}, false
		}
		item := domain.SourceItem{
			ExternalID: slackExternalID(e.Channel, e.Message.TS),
			ObjectType: "messages",
			Content:    e.Message.Text,
			Author:     e.Message.User,
		}
		if e.Message.Edited != nil {
			item.SourceUpdatedAt = parseSlackTimestamp(e.Message.Edited.TS)
		}
		return item, true
	}
	return domain.SourceItem{}, false
}

// slackExternalID is the id a message has in knowledge — the one the history
// sync creates it under (providers.SlackProvider.SyncMessages).
func slackExternalID(channel, ts string) string { return "slack-" + channel + "-" + ts }

// parseSlackTimestamp converts a Slack ts ("1759000000.000100", also the
// format of an edit time) into a time; the zero time when it is not one.
func parseSlackTimestamp(ts string) time.Time {
	f, err := strconv.ParseFloat(ts, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(int64(f), 0).UTC()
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
	eventRow, duplicate, err := c.claimDelivery(ctx, provider, idempotencyKey, summary)
	if err != nil {
		return nil, err
	}
	if duplicate {
		metrics.CountWebhook(provider, "duplicate")
		res.EventType = "duplicate"
		return res, nil
	}
	if eventRow != nil {
		defer func() { _ = c.repo.MarkWebhookProcessed(ctx, eventRow.ID) }()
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

// claimDelivery records a delivery once, so a redelivery of the same event is
// not acted on twice. It returns the persisted row (nil when the controller
// has no repository) and duplicate=true when this event was already claimed.
// Only a routing summary is ever stored — never the message or issue text.
func (c *WebhookController) claimDelivery(ctx context.Context, provider, idempotencyKey string, summary map[string]any) (*domain.WebhookEvent, bool, error) {
	if c.repo == nil {
		return nil, false, nil
	}
	if existing, err := c.repo.GetWebhookEvent(ctx, idempotencyKey); err == nil && existing != nil && existing.ID != "" {
		return nil, true, nil
	}
	payload, _ := json.Marshal(summary)
	ev := &domain.WebhookEvent{
		ID: uuid.NewString(), ProviderName: provider, ExternalEventID: strings.TrimPrefix(idempotencyKey, provider+":"),
		IdempotencyKey: idempotencyKey, Payload: payload, CreatedAt: c.now(),
	}
	if err := c.repo.SaveWebhookEvent(ctx, ev); err != nil {
		return nil, false, fmt.Errorf("webhook: failed to persist event: %w", err)
	}
	return ev, false, nil
}

// applyItem applies one item change (a Slack message edit or deletion) to
// every connection the delivery maps to. It queues no sync: the event is the
// whole truth about the one message it names, and for a deletion a sync would
// re-read history that no longer contains that message. A connection whose
// change could not be applied is logged and not counted — ItemsApplied counts
// only what happened.
func (c *WebhookController) applyItem(
	ctx context.Context,
	provider, idempotencyKey, eventType string,
	keys []string,
	summary map[string]any,
	item domain.SourceItem,
) (*domain.WebhookResult, error) {
	res := &domain.WebhookResult{Acknowledged: true, EventType: eventType}
	eventRow, duplicate, err := c.claimDelivery(ctx, provider, idempotencyKey, summary)
	if err != nil {
		return nil, err
	}
	if duplicate {
		metrics.CountWebhook(provider, "duplicate")
		res.EventType = "duplicate"
		return res, nil
	}
	if eventRow != nil {
		defer func() { _ = c.repo.MarkWebhookProcessed(ctx, eventRow.ID) }()
	}
	if c.routes == nil || c.items == nil || len(keys) == 0 {
		metrics.CountWebhook(provider, "unmapped")
		return res, nil
	}
	conns, err := c.routes.Routes(ctx, provider, keys)
	if err != nil {
		return nil, fmt.Errorf("webhook: map event to connections: %w", err)
	}
	res.Connections = len(conns)
	for _, r := range conns {
		if err := c.items.ApplyItemChange(ctx, r.OrgID, r.ConnectorID, item); err != nil {
			c.log.Warn("webhook: item change not applied", "provider", provider, "connector_id", r.ConnectorID,
				"external_id", item.ExternalID, "error", err)
			continue
		}
		res.ItemsApplied++
	}
	if res.ItemsApplied == 0 {
		metrics.CountWebhook(provider, "unmapped")
	} else {
		metrics.CountWebhook(provider, "accepted")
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
