package providers

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/connector/domain"
)

// SlackProvider is the Slack integration adapter.
// It supports message polling, channel discovery, attachment sync, and webhook events.
type SlackProvider struct {
	baseProvider
	botToken string
	teamID   string
}

// NewSlackProvider creates a new Slack connector adapter.
func NewSlackProvider() *SlackProvider {
	return &SlackProvider{}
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
	}
}

func (p *SlackProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:        true,
		SupportsPolling:      true,
		SupportsWebhook:      true,
		SupportsIncremental:  true,
		SupportsAttachments:  true,
		SupportsUsers:        true,
		SupportsChannels:     true,
		SupportsDeleteEvents: true,
	}
}

func (p *SlackProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if t, ok := cfg.Config["team_id"].(string); ok {
		p.teamID = t
	}
	return nil
}

func (p *SlackProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	// In production: decrypt the payload and extract bot_token
	// For MVP: set a stub token to allow compilation and test flows
	p.botToken = "xoxb-stub-token"
	return nil
}

func (p *SlackProvider) Validate(ctx context.Context) error {
	if p.botToken == "" {
		return fmt.Errorf("slack: no bot token configured")
	}
	return nil
}

func (p *SlackProvider) Discover(ctx context.Context) (*domain.DiscoveryResult, error) {
	// Production: call Slack conversations.list API
	return &domain.DiscoveryResult{
		Channels: []string{"#general", "#engineering", "#product"},
	}, nil
}

func (p *SlackProvider) SyncMessages(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	// Production: call Slack conversations.history with oldest=cp.CheckpointValue
	// Stub: return sample messages for MVP testing
	newTS := fmt.Sprintf("%.6f", float64(time.Now().UnixMicro())/1e6)
	messages := []*domain.CanonicalMessage{
		{
			ExternalID: "slack-msg-001",
			ChannelID:  "C01234",
			AuthorID:   "U001",
			AuthorName: "alice@example.com",
			Content:    "The Q3 roadmap is finalized. Please review the Notion doc.",
			Timestamp:  time.Now().Add(-1 * time.Hour),
		},
	}
	return &domain.SyncResult{
		ObjectType:    "messages",
		Messages:      messages,
		NewCheckpoint: newTS,
		ItemsTotal:    len(messages),
	}, nil
}

func (p *SlackProvider) SyncChannels(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	// Production: call Slack conversations.list API
	return &domain.SyncResult{
		ObjectType:    "channels",
		NewCheckpoint: cp.CheckpointValue,
		ItemsTotal:    3,
	}, nil
}

func (p *SlackProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	// Slack files are handled via SyncAttachments
	return &domain.SyncResult{ObjectType: "documents", NewCheckpoint: cp.CheckpointValue}, nil
}

func (p *SlackProvider) SyncAttachments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	// Production: call Slack files.list API
	attachments := []*domain.CanonicalAttachment{
		{
			ExternalID:  "slack-file-001",
			ParentID:    "slack-msg-001",
			ParentType:  "message",
			Filename:    "q3_roadmap.pdf",
			ContentType: "application/pdf",
			Size:        204800,
			DownloadURL: "https://files.slack.com/stub/q3_roadmap.pdf",
			CreatedAt:   time.Now().Add(-2 * time.Hour),
		},
	}
	return &domain.SyncResult{
		ObjectType:    "attachments",
		Attachments:   attachments,
		NewCheckpoint: cp.CheckpointValue,
		ItemsTotal:    len(attachments),
	}, nil
}

func (p *SlackProvider) HandleWebhook(ctx context.Context, event *domain.WebhookEvent) (*domain.WebhookResult, error) {
	// Production: parse event type and route to appropriate handler
	return &domain.WebhookResult{
		Acknowledged: true,
		EventType:    "message",
		ItemsQueued:  1,
	}, nil
}
