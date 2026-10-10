package webhooks

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"company-brain/api/internal/connector/application"
	"company-brain/api/internal/connector/domain"
	"company-brain/api/internal/connector/infrastructure"
)

func slackSign(secret, ts string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("v0:" + ts + ":"))
	mac.Write(body)
	return "v0=" + hex.EncodeToString(mac.Sum(nil))
}

func TestVerifySlack(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	body := []byte(`{"type":"event_callback","team_id":"T1"}`)
	ts := strconv.FormatInt(now.Unix(), 10)
	ok := map[string]string{"X-Slack-Request-Timestamp": ts, "X-Slack-Signature": slackSign("s3cret", ts, body)}
	if err := VerifySlack("s3cret", ok, body, now); err != nil {
		t.Fatalf("valid: %v", err)
	}
	// Header names are matched case-insensitively.
	lower := map[string]string{"x-slack-request-timestamp": ts, "x-slack-signature": slackSign("s3cret", ts, body)}
	if err := VerifySlack("s3cret", lower, body, now); err != nil {
		t.Fatalf("valid (lower-case headers): %v", err)
	}
	bad := map[string]string{"X-Slack-Request-Timestamp": ts, "X-Slack-Signature": slackSign("other", ts, body)}
	if err := VerifySlack("s3cret", bad, body, now); !errors.Is(err, ErrWebhookRejected) {
		t.Fatalf("wrong secret: %v", err)
	}
	if err := VerifySlack("s3cret", ok, []byte(`{"type":"event_callback","team_id":"T2"}`), now); err == nil {
		t.Fatal("a tampered body must fail")
	}
	staleTS := strconv.FormatInt(now.Add(-6*time.Minute).Unix(), 10)
	stale := map[string]string{"X-Slack-Request-Timestamp": staleTS, "X-Slack-Signature": slackSign("s3cret", staleTS, body)}
	if err := VerifySlack("s3cret", stale, body, now); err == nil {
		t.Fatal("a correctly signed but stale request (replay) must fail")
	}
	if err := VerifySlack("", ok, body, now); err == nil {
		t.Fatal("no signing secret: refuse")
	}
	if err := VerifySlack("s3cret", map[string]string{}, body, now); err == nil {
		t.Fatal("unsigned: refuse")
	}
}

func TestVerifyGitHub(t *testing.T) {
	body := []byte(`{"repository":{"full_name":"Acme/API"}}`)
	mac := hmac.New(sha256.New, []byte("gh-secret"))
	mac.Write(body)
	good := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if err := VerifyGitHub("gh-secret", map[string]string{"X-Hub-Signature-256": good}, body); err != nil {
		t.Fatalf("valid: %v", err)
	}
	if err := VerifyGitHub("gh-secret", map[string]string{"X-Hub-Signature-256": good}, append(body, ' ')); err == nil {
		t.Fatal("tampered body")
	}
	if err := VerifyGitHub("other", map[string]string{"X-Hub-Signature-256": good}, body); err == nil {
		t.Fatal("wrong secret")
	}
	if err := VerifyGitHub("gh-secret", map[string]string{"X-Hub-Signature": "sha1=abc"}, body); err == nil {
		t.Fatal("the legacy sha1 header alone is not accepted")
	}
	if err := VerifyGitHub("", map[string]string{"X-Hub-Signature-256": good}, body); err == nil {
		t.Fatal("no secret: refuse")
	}
}

type fakeRoutes struct {
	got []string
	out []infrastructure.Route
}

func (f *fakeRoutes) Routes(_ context.Context, provider string, keys []string) ([]infrastructure.Route, error) {
	f.got = append(f.got, provider)
	f.got = append(f.got, keys...)
	return f.out, nil
}

type fakeEnqueuer struct{ reqs []application.EnqueueRequest }

func (f *fakeEnqueuer) Enqueue(_ context.Context, r application.EnqueueRequest) (*domain.SyncJob, error) {
	f.reqs = append(f.reqs, r)
	return &domain.SyncJob{ID: "j"}, nil
}

type appliedItem struct {
	orgID, connectorID string
	item               domain.SourceItem
}

type fakeApplier struct{ applied []appliedItem }

func (f *fakeApplier) ApplyItemChange(_ context.Context, orgID, connectorID string, it domain.SourceItem) error {
	f.applied = append(f.applied, appliedItem{orgID: orgID, connectorID: connectorID, item: it})
	return nil
}

// slackDelivery signs a Slack Events API payload the way Slack does.
func slackDelivery(t *testing.T, c *WebhookController, body []byte) (*domain.WebhookResult, error) {
	t.Helper()
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	return c.HandleWebhookRequest(context.Background(), "slack", map[string]string{
		"X-Slack-Request-Timestamp": ts, "X-Slack-Signature": slackSign("s3cret", ts, body)}, body)
}

// A deletion names one message. It becomes a tombstone for that message's own
// item — not a queued sync, which would read a history the message is no
// longer in and tombstone nothing.
func TestSlackMessageDeletedAppliesATombstone(t *testing.T) {
	t.Setenv("SLACK_SIGNING_SECRET", "s3cret")
	routes := &fakeRoutes{out: []infrastructure.Route{{ConnectorID: "c1", OrgID: "o1"}}}
	enq, applier := &fakeEnqueuer{}, &fakeApplier{}
	c := &WebhookController{log: slog.New(slog.NewTextHandler(io.Discard, nil)), now: time.Now}
	c.SetSyncRouting(routes, enq, 5*time.Second, nil)
	c.SetItemApplier(applier)

	// deleted_ts is the message that went away; ts is what the event hangs
	// off — here the thread's parent. The tombstone must name the reply.
	res, err := slackDelivery(t, c, []byte(`{"type":"event_callback","team_id":"T1","event_id":"Ev1",
		"event":{"type":"message","subtype":"message_deleted","channel":"C1",
		         "ts":"1790000000.000200","deleted_ts":"1790000000.000100"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.ItemsApplied != 1 || res.SyncsQueued != 0 || len(enq.reqs) != 0 {
		t.Fatalf("res %+v, enqueued %v; a deletion must not queue a sync", res, enq.reqs)
	}
	if res.EventType != "message.message_deleted" {
		t.Fatalf("event type %q", res.EventType)
	}
	if len(applier.applied) != 1 {
		t.Fatalf("applied %+v", applier.applied)
	}
	got := applier.applied[0]
	if got.orgID != "o1" || got.connectorID != "c1" || !got.item.Deleted ||
		got.item.ExternalID != "slack-C1-1790000000.000100" || got.item.ObjectType != "messages" {
		t.Fatalf("applied %+v", got)
	}
}

// An edit re-ingests the same item, under the id the history sync created
// with the message's ts, carrying the new text and the edit time.
func TestSlackMessageChangedUpdatesTheSameItem(t *testing.T) {
	t.Setenv("SLACK_SIGNING_SECRET", "s3cret")
	routes := &fakeRoutes{out: []infrastructure.Route{{ConnectorID: "c1", OrgID: "o1"}}}
	applier := &fakeApplier{}
	c := &WebhookController{log: slog.New(slog.NewTextHandler(io.Discard, nil)), now: time.Now}
	c.SetSyncRouting(routes, &fakeEnqueuer{}, 5*time.Second, nil)
	c.SetItemApplier(applier)

	res, err := slackDelivery(t, c, []byte(`{"type":"event_callback","team_id":"T1","event_id":"Ev2",
		"event":{"type":"message","subtype":"message_changed","channel":"C1",
		         "message":{"ts":"1790000000.000100","user":"U1","text":"ship Tuesday",
		                    "edited":{"user":"U1","ts":"1790000500.000000"}},
		         "previous_message":{"ts":"1790000000.000100","text":"ship Friday"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.ItemsApplied != 1 {
		t.Fatalf("res %+v", res)
	}
	got := applier.applied[0].item
	if got.ExternalID != "slack-C1-1790000000.000100" || got.Deleted || got.Content != "ship Tuesday" || got.Author != "U1" {
		t.Fatalf("applied %+v", got)
	}
	if got.SourceUpdatedAt.Unix() != 1790000500 {
		t.Fatalf("edit time %v", got.SourceUpdatedAt)
	}
}

// Every other Slack event keeps the old behaviour — a debounced sync — and
// so do single-message events when no applier is wired.
func TestSlackOtherEventsStillQueueASync(t *testing.T) {
	t.Setenv("SLACK_SIGNING_SECRET", "s3cret")
	routes := &fakeRoutes{out: []infrastructure.Route{{ConnectorID: "c1", OrgID: "o1"}}}
	enq := &fakeEnqueuer{}
	c := &WebhookController{log: slog.New(slog.NewTextHandler(io.Discard, nil)), now: time.Now}
	c.SetSyncRouting(routes, enq, 5*time.Second, nil)
	c.SetItemApplier(&fakeApplier{})

	if res, err := slackDelivery(t, c, []byte(`{"type":"event_callback","team_id":"T1","event_id":"Ev3",
		"event":{"type":"message","channel":"C1","ts":"1790000000.000300","text":"hello"}}`)); err != nil || res.SyncsQueued != 1 {
		t.Fatalf("a new message must still queue a sync: %+v %v", res, err)
	}

	// No applier: the deletion falls back to a sync rather than being lost.
	bare := &WebhookController{log: slog.New(slog.NewTextHandler(io.Discard, nil)), now: time.Now}
	bare.SetSyncRouting(routes, enq, 5*time.Second, nil)
	if res, err := slackDelivery(t, bare, []byte(`{"type":"event_callback","team_id":"T1","event_id":"Ev4",
		"event":{"type":"message","subtype":"message_deleted","channel":"C1","deleted_ts":"1790000000.000100"}}`)); err != nil || res.SyncsQueued != 1 {
		t.Fatalf("without an applier the event must fall back to a sync: %+v %v", res, err)
	}
	if len(enq.reqs) != 2 {
		t.Fatalf("queued %v", enq.reqs)
	}
}

// A verified GitHub push maps to its connection by repository and queues a
// debounced webhook sync; ping and unrelated events queue nothing; the
// result counts only what was queued.
func TestGitHubDeliveryQueuesDebouncedSync(t *testing.T) {
	t.Setenv("GITHUB_WEBHOOK_SECRET", "gh-secret")
	routes := &fakeRoutes{out: []infrastructure.Route{{ConnectorID: "c1", OrgID: "o1"}}}
	enq := &fakeEnqueuer{}
	c := &WebhookController{log: slog.New(slog.NewTextHandler(io.Discard, nil)), now: time.Now}
	c.SetSyncRouting(routes, enq, 5*time.Second, nil)
	body := []byte(`{"repository":{"full_name":"Acme/API"},"installation":{"id":42}}`)
	mac := hmac.New(sha256.New, []byte("gh-secret"))
	mac.Write(body)
	h := map[string]string{"X-Hub-Signature-256": "sha256=" + hex.EncodeToString(mac.Sum(nil)), "X-Github-Event": "push", "X-Github-Delivery": "d1"}
	res, err := c.HandleWebhookRequest(context.Background(), "github", h, body)
	if err != nil || res.SyncsQueued != 1 || res.Connections != 1 {
		t.Fatalf("res %+v err %v", res, err)
	}
	if len(routes.got) != 3 || routes.got[1] != "repo:acme/api" || routes.got[2] != "installation:42" {
		t.Fatalf("route keys %v", routes.got)
	}
	if r := enq.reqs[0]; r.Trigger != domain.TriggerWebhook || r.Delay != 5*time.Second || r.ConnectorID != "c1" || r.OrgID != "o1" {
		t.Fatalf("enqueue %+v", r)
	}
	h["X-Github-Event"] = "ping"
	if res, err := c.HandleWebhookRequest(context.Background(), "github", h, body); err != nil || res.SyncsQueued != 0 || len(enq.reqs) != 1 {
		t.Fatalf("ping queued a sync: %+v %v", res, err)
	}
	h["X-Hub-Signature-256"] = "sha256=00"
	h["X-Github-Event"] = "push"
	if _, err := c.HandleWebhookRequest(context.Background(), "github", h, body); !errors.Is(err, ErrWebhookRejected) {
		t.Fatalf("bad signature: %v", err)
	}
}

// Slack's url_verification handshake is answered only for a signed request.
func TestSlackChallengeRequiresSignature(t *testing.T) {
	t.Setenv("SLACK_SIGNING_SECRET", "s3cret")
	c := &WebhookController{log: slog.New(slog.NewTextHandler(io.Discard, nil)), now: time.Now}
	body := []byte(`{"type":"url_verification","challenge":"abc"}`)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	res, err := c.HandleWebhookRequest(context.Background(), "slack", map[string]string{
		"X-Slack-Request-Timestamp": ts, "X-Slack-Signature": slackSign("s3cret", ts, body)}, body)
	if err != nil || res.Challenge != "abc" {
		t.Fatalf("signed handshake: %+v %v", res, err)
	}
	if _, err := c.HandleWebhookRequest(context.Background(), "slack", map[string]string{}, body); err == nil {
		t.Fatal("an unsigned handshake must not be echoed")
	}
}
