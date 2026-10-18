package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"company-brain/api/internal/connector/domain"

	"github.com/google/uuid"
)

const slackAPIBase = "https://slack.com/api"

// SlackProvider is the Slack integration adapter.
//
// Credential payload (ConnectorCredential.EncryptedPayload, JSON):
//   - {"token": "xoxb-..."} — a bot token with channels:read + channels:history
//
// Configuration keys:
//   - "team_id": optional workspace filter
//   - "channels": optional []string of channel IDs to sync (default: every
//     public channel the bot is a member of)
type SlackProvider struct {
	baseProvider
	botToken string
	teamID   string
	channels []string
	client   *http.Client
	// teamURL ("https://acme.slack.com/") builds message permalinks; users
	// caches user id → display name. Both per provider instance (one run).
	teamURL string
	users   map[string]string
	// learnedTeam is the workspace id auth.test reported (webhook routing).
	learnedTeam string
}

// NewSlackProvider creates a new Slack connector adapter.
func NewSlackProvider() *SlackProvider {
	return &SlackProvider{client: &http.Client{Timeout: 30 * time.Second}}
}

func (p *SlackProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "slack",
		DisplayName:      "Slack",
		Version:          "1.0.0",
		APIVersion:       "v2",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Synchronize Slack channels, messages, threads, and file attachments into the knowledge base.",
		LogoURL:          "https://a.slack-edge.com/80588/marketing/img/icons/icon_slack_hash_colored.png",
		Scopes:           []string{"channels:read", "channels:history", "files:read", "users:read"},
		SupportedObjects: []string{"messages", "channels", "attachments", "users"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 50, RequestsPerDay: 72000, BurstSize: 10},
		Capabilities:     p.Capabilities(),
		Implemented:      true,
	}
}

func (p *SlackProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsAPIKey:       true,
		SupportsPolling:      true,
		SupportsWebhook:      true,
		SupportsIncremental:  true,
		SupportsAttachments:  true,
		SupportsUsers:        true,
		SupportsChannels:     true,
		SupportsDeleteEvents: true,
		IngestKinds:          []string{"messages"},
	}
}

func (p *SlackProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if cfg == nil || cfg.Config == nil {
		return nil
	}
	if t, ok := cfg.Config["team_id"].(string); ok {
		p.teamID = t
	}
	if raw, ok := cfg.Config["channels"].([]interface{}); ok {
		for _, c := range raw {
			if s, ok := c.(string); ok && s != "" {
				p.channels = append(p.channels, s)
			}
		}
	}
	return nil
}

// Authenticate reads the bot token from the credential payload: {"token": "xoxb-..."}.
func (p *SlackProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	if cred == nil || len(cred.EncryptedPayload) == 0 {
		return fmt.Errorf("slack: no credential configured")
	}
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(cred.EncryptedPayload, &payload); err != nil {
		return fmt.Errorf("slack: invalid credential payload: %w", err)
	}
	if payload.Token == "" {
		return fmt.Errorf("slack: credential payload has no token")
	}
	p.botToken = payload.Token
	return nil
}

func (p *SlackProvider) Validate(ctx context.Context) error {
	if p.botToken == "" {
		return fmt.Errorf("slack: no bot token configured")
	}
	var res struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
		Team  string `json:"team"`
	}
	if err := p.call(ctx, "auth.test", nil, &res); err != nil {
		return fmt.Errorf("slack: auth.test failed: %w", err)
	}
	if !res.OK {
		return fmt.Errorf("slack: auth.test rejected token: %s", res.Error)
	}
	return nil
}

func (p *SlackProvider) Discover(ctx context.Context) (*domain.DiscoveryResult, error) {
	channels, err := p.listChannels(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(channels))
	for _, c := range channels {
		names = append(names, "#"+c.Name)
	}
	return &domain.DiscoveryResult{Channels: names}, nil
}

type slackChannel struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	IsMember bool   `json:"is_member"`
}

// listChannels enumerates every channel, following the cursor. A single page
// would quietly sync only the first 200 channels of a large workspace, and
// nothing downstream could tell that the rest existed.
func (p *SlackProvider) listChannels(ctx context.Context) ([]slackChannel, error) {
	var channels []slackChannel
	cursor := ""
	for page := 0; ; page++ {
		if page == maxSlackPages {
			// Ten thousand channels is not a workspace; it is a cursor that
			// is not advancing. Refusing is honest — returning the pages
			// seen so far would look like a workspace that small.
			return nil, fmt.Errorf("slack: conversations.list did not finish after %d pages", maxSlackPages)
		}
		var res struct {
			OK               bool           `json:"ok"`
			Error            string         `json:"error"`
			Channels         []slackChannel `json:"channels"`
			ResponseMetadata struct {
				NextCursor string `json:"next_cursor"`
			} `json:"response_metadata"`
		}
		params := url.Values{"types": {"public_channel"}, "limit": {"200"}, "exclude_archived": {"true"}}
		if p.teamID != "" {
			params.Set("team_id", p.teamID)
		}
		if cursor != "" {
			params.Set("cursor", cursor)
		}
		if err := p.call(ctx, "conversations.list?"+params.Encode(), nil, &res); err != nil {
			return nil, err
		}
		if !res.OK {
			return nil, fmt.Errorf("slack: conversations.list: %s", res.Error)
		}
		channels = append(channels, res.Channels...)
		if cursor = res.ResponseMetadata.NextCursor; cursor == "" {
			return channels, nil
		}
	}
}

// maxSlackPages bounds one sync's paging. Reaching it is reported, never
// papered over (see SyncMessages).
const maxSlackPages = 10

// historyPageSize is messages per conversations.history call.
const historyPageSize = 200

// SyncMessages pulls channel history newer than the checkpoint (a Slack ts).
// Only channels the bot is a member of are readable with channels:history.
//
// One item per message, keyed by the message's ts — the id the deletion
// events Slack delivers on the webhook path name, so a delete or an edit maps
// back to the item it changed. A thread reply carries its parent's ts in
// ThreadID, so a reply is its own item without becoming a new topic.
//
// Deletions are NOT visible here: conversations.history does not return a
// deleted message at all, so a tombstone can only come from the
// message_deleted webhook event (internal/connector/webhooks).
func (p *SlackProvider) SyncMessages(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	channels, err := p.listChannels(ctx)
	if err != nil {
		return nil, err
	}

	wanted := func(c slackChannel) bool {
		if !c.IsMember {
			return false
		}
		if len(p.channels) == 0 {
			return true
		}
		for _, id := range p.channels {
			if id == c.ID || id == c.Name {
				return true
			}
		}
		return false
	}

	var msgs []*domain.CanonicalMessage
	maxTS := cp.CheckpointValue
	p.loadTeamURL(ctx)
	truncated := false
	for _, c := range channels {
		if !wanted(c) || truncated {
			continue
		}
		// conversations.history answers newest-first and its cursor walks
		// backwards, so the window below the checkpoint is read from the top
		// down. Every page must be consumed before the checkpoint may move:
		// a ts cursor can only say "everything up to here was read", and
		// stopping early would advance it past messages nobody read.
		cursor := ""
		for page := 0; page < maxSlackPages; page++ {
			params := url.Values{"channel": {c.ID}, "limit": {strconv.Itoa(historyPageSize)}}
			if cp.CheckpointValue != "" {
				params.Set("oldest", cp.CheckpointValue)
			}
			if cursor != "" {
				params.Set("cursor", cursor)
			}
			var hist struct {
				OK               bool           `json:"ok"`
				Error            string         `json:"error"`
				Messages         []slackMessage `json:"messages"`
				ResponseMetadata struct {
					NextCursor string `json:"next_cursor"`
				} `json:"response_metadata"`
			}
			if err := p.call(ctx, "conversations.history?"+params.Encode(), nil, &hist); err != nil {
				return nil, fmt.Errorf("slack: history %s: %w", c.Name, err)
			}
			if !hist.OK {
				return nil, fmt.Errorf("slack: history %s: %s", c.Name, hist.Error)
			}
			for _, m := range hist.Messages {
				// Subtypes are the channel's own bookkeeping — joins, leaves,
				// bot posts, purpose changes — not something a person said.
				// (Edits and deletions are not history items at all; they
				// arrive as message_changed / message_deleted events.)
				if m.Subtype != "" || m.Text == "" {
					continue
				}
				ts := parseSlackTS(m.TS)
				var thread *string
				if m.ThreadTS != "" && m.ThreadTS != m.TS {
					t := m.ThreadTS
					thread = &t
				}
				meta := map[string]string{"channel_name": c.Name}
				if link := p.permalink(c.ID, m.TS); link != "" {
					meta["permalink"] = link
				}
				msgs = append(msgs, &domain.CanonicalMessage{
					ExternalID: fmt.Sprintf("slack-%s-%s", c.ID, m.TS),
					ChannelID:  c.ID,
					AuthorID:   m.User,
					AuthorName: p.userName(ctx, m.User),
					Content:    m.Text,
					ThreadID:   thread,
					Metadata:   meta,
					Timestamp:  ts,
					EditedAt:   parseSlackTS(m.Edited.TS),
				})
				if m.TS > maxTS {
					maxTS = m.TS
				}
			}
			if cursor = hist.ResponseMetadata.NextCursor; cursor == "" {
				break
			}
			if page == maxSlackPages-1 {
				truncated = true
			}
		}
	}

	// A channel with more history than one sync may read: leave the
	// checkpoint where it was and report that there is more. Advancing it
	// would step over the unread tail, and the engine logs the "more to
	// fetch, cursor did not move" warning this shape produces.
	if truncated {
		return &domain.SyncResult{
			ObjectType:    "messages",
			Messages:      msgs,
			NewCheckpoint: cp.CheckpointValue,
			HasMore:       true,
			ItemsTotal:    len(msgs),
		}, nil
	}
	return &domain.SyncResult{
		ObjectType:    "messages",
		Messages:      msgs,
		NewCheckpoint: maxTS,
		ItemsTotal:    len(msgs),
	}, nil
}

// slackMessage is one conversations.history item.
type slackMessage struct {
	TS       string `json:"ts"`
	User     string `json:"user"`
	Text     string `json:"text"`
	ThreadTS string `json:"thread_ts"`
	Subtype  string `json:"subtype"`
	// Edited is present once the text has been changed; TS is the edit time.
	Edited struct {
		TS string `json:"ts"`
	} `json:"edited"`
}

// loadTeamURL reads the workspace URL once (auth.test), best effort.
func (p *SlackProvider) loadTeamURL(ctx context.Context) {
	if p.teamURL != "" {
		return
	}
	var res struct {
		OK     bool   `json:"ok"`
		URL    string `json:"url"`
		TeamID string `json:"team_id"`
	}
	if err := p.call(ctx, "auth.test", nil, &res); err == nil && res.OK {
		p.teamURL, p.learnedTeam = res.URL, res.TeamID
	}
}

// permalink is a message's link in the Slack app
// (https://acme.slack.com/archives/C123/p1700000000000100), "" when the
// workspace URL is unknown.
func (p *SlackProvider) permalink(channelID, ts string) string {
	if p.teamURL == "" || ts == "" {
		return ""
	}
	base := p.teamURL
	if !strings.HasSuffix(base, "/") {
		base += "/"
	}
	return base + "archives/" + channelID + "/p" + strings.ReplaceAll(ts, ".", "")
}

// userName resolves a Slack user id to a display name (users.info, cached;
// falls back to the id).
func (p *SlackProvider) userName(ctx context.Context, id string) string {
	if id == "" {
		return ""
	}
	if p.users == nil {
		p.users = map[string]string{}
	}
	if n, ok := p.users[id]; ok {
		return n
	}
	name := id
	var res struct {
		OK   bool `json:"ok"`
		User struct {
			Name     string `json:"name"`
			RealName string `json:"real_name"`
			Profile  struct {
				DisplayName string `json:"display_name"`
				RealName    string `json:"real_name"`
			} `json:"profile"`
		} `json:"user"`
	}
	if err := p.call(ctx, "users.info?"+url.Values{"user": {id}}.Encode(), nil, &res); err == nil && res.OK {
		for _, n := range []string{res.User.Profile.DisplayName, res.User.Profile.RealName, res.User.RealName, res.User.Name} {
			if n != "" {
				name = n
				break
			}
		}
	}
	p.users[id] = name
	return name
}

func (p *SlackProvider) SyncChannels(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	channels, err := p.listChannels(ctx)
	if err != nil {
		return nil, err
	}
	return &domain.SyncResult{
		ObjectType:    "channels",
		NewCheckpoint: cp.CheckpointValue,
		ItemsTotal:    len(channels),
	}, nil
}

func (p *SlackProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	// Slack has no first-class documents; content arrives via messages.
	return &domain.SyncResult{ObjectType: "documents", NewCheckpoint: cp.CheckpointValue}, nil
}

// Slack Events API deliveries are verified (v0 signing secret), mapped to
// their connection by team id and turned into an incremental sync by the
// webhook controller (connector/webhooks); the provider itself does nothing
// per event, so it keeps baseProvider's HandleWebhook.

// ─── Actions extension (Phase 6) ────────────────────────────────────────────

// SupportsAction reports whether Slack provider can perform the named action.
func (p *SlackProvider) SupportsAction(action string) bool {
	return action == "slack_post"
}

// ExecuteAction handles write-back actions (vision §6.5, gated by Autonomy Ladder).
// Supported: slack_post with payload {text: string, channel?: string}.
// Uses stored botToken from Authenticate (encrypted credential via security.Cipher).
// Stubbed with log when no token (tests / no credential) — like Phase 4 fakePool.
func (p *SlackProvider) ExecuteAction(ctx context.Context, workspaceID, actorID uuid.UUID, action string, payload json.RawMessage) (json.RawMessage, error) {
	if action != "slack_post" {
		return nil, fmt.Errorf("slack: unsupported action %q", action)
	}
	text, channel, err := parseSlackPayload(payload)
	if err != nil {
		return nil, err
	}
	if p.botToken == "" {
		// Never report success for something that did not happen.
		return nil, fmt.Errorf("Slack %w", ErrActionNotConnected)
	}
	return p.postToSlack(ctx, channel, text)
}

func parseSlackPayload(payload json.RawMessage) (string, string, error) {
	var pl struct {
		Text    string `json:"text"`
		Channel string `json:"channel"`
	}
	if err := json.Unmarshal(payload, &pl); err != nil {
		return "", "", fmt.Errorf("slack: invalid payload: %w", err)
	}
	if pl.Text == "" {
		return "", "", fmt.Errorf("slack: text required")
	}
	if pl.Channel == "" {
		pl.Channel = "#general"
	}
	return pl.Text, pl.Channel, nil
}

func (p *SlackProvider) postToSlack(ctx context.Context, channel, text string) (json.RawMessage, error) {
	body, _ := json.Marshal(map[string]string{"channel": channel, "text": text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, slackAPIBase+"/chat.postMessage", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.botToken)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("slack API %d: %.200s", resp.StatusCode, string(raw))
	}
	var res struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
		TS    string `json:"ts"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	if !res.OK {
		return nil, fmt.Errorf("slack chat.postMessage: %s", res.Error)
	}
	out, _ := json.Marshal(map[string]any{"ok": true, "ts": res.TS, "channel": channel, "text": text})
	return json.RawMessage(out), nil
}

// ─── helpers ─────────────────────────────────────────────────────────────────

func (p *SlackProvider) call(ctx context.Context, method string, body io.Reader, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, slackAPIBase+"/"+method, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.botToken)
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return domain.NewHTTPError("slack "+strings.SplitN(method, "?", 2)[0], resp, raw)
	}
	var env struct {
		OK    *bool  `json:"ok"`
		Error string `json:"error"`
	}
	if json.Unmarshal(raw, &env) == nil && env.OK != nil && !*env.OK && slackAuthErrors[env.Error] {
		// The token was revoked or the app uninstalled: no retry helps.
		return fmt.Errorf("slack %s: %s: %w", strings.SplitN(method, "?", 2)[0], env.Error, domain.ErrAuthRevoked)
	}
	return json.Unmarshal(raw, out)
}

// slackAuthErrors are Slack API errors meaning the grant is gone.
var slackAuthErrors = map[string]bool{
	"invalid_auth": true, "not_authed": true, "token_revoked": true, "token_expired": true,
	"account_inactive": true, "app_uninstalled": true,
}

// WebhookProvider / WebhookRouteKeys route Slack Events API deliveries to
// this connection by the workspace (team) id learned from auth.test.
func (p *SlackProvider) WebhookProvider() string { return "slack" }

func (p *SlackProvider) WebhookRouteKeys() []string {
	keys := []string{}
	for _, t := range []string{p.learnedTeam, p.teamID} {
		if t != "" {
			keys = append(keys, "team:"+t)
		}
	}
	return keys
}

// parseSlackTS converts a Slack "1234567890.123456" ts into time.Time.
func parseSlackTS(ts string) time.Time {
	f, err := strconv.ParseFloat(ts, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(int64(f), 0).UTC()
}
