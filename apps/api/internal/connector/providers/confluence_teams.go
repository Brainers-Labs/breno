package providers

import (
	"context"
	"fmt"

	"company-brain/api/internal/connector/domain"
)

// ConfluenceProvider syncs Confluence spaces, pages, and blog posts.
type ConfluenceProvider struct {
	baseProvider
	token   string
	baseURL string
}

func NewConfluenceProvider() *ConfluenceProvider { return &ConfluenceProvider{} }

func (p *ConfluenceProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "confluence",
		DisplayName:      "Confluence",
		Version:          "1.0.0",
		APIVersion:       "v2",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Confluence spaces, pages, and technical documentation.",
		LogoURL:          "https://wac-cdn.atlassian.com/assets/img/favicons/atlassian/favicon.png",
		Scopes:           []string{"read:confluence-content.all", "read:confluence-space.summary"},
		SupportedObjects: []string{"documents"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 60, BurstSize: 10},
		Capabilities:     p.Capabilities(),
	}
}

func (p *ConfluenceProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPAT:         true,
		SupportsPolling:     true,
		SupportsIncremental: true,
		SupportsAttachments: true,
	}
}

func (p *ConfluenceProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if u, ok := cfg.Config["base_url"].(string); ok {
		p.baseURL = u
	}
	return nil
}

func (p *ConfluenceProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "confluence-stub-token"
	return nil
}

func (p *ConfluenceProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("confluence: no token configured")
	}
	return nil
}

func (p *ConfluenceProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	// Production: GET /wiki/rest/api/content with lastModified >= checkpoint cursor
	return &domain.SyncResult{ObjectType: "documents", NewCheckpoint: cp.CheckpointValue, ItemsTotal: 0}, nil
}

// ---- Microsoft Teams ----

// TeamsProvider integrates Microsoft Teams channels, messages, and attachments.
type TeamsProvider struct {
	baseProvider
	token  string
	tenant string
}

func NewTeamsProvider() *TeamsProvider { return &TeamsProvider{} }

func (p *TeamsProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "microsoft_teams",
		DisplayName:      "Microsoft Teams",
		Version:          "1.0.0",
		APIVersion:       "v1.0",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Microsoft Teams channels, messages, and meeting notes.",
		LogoURL:          "https://upload.wikimedia.org/wikipedia/commons/thumb/c/c9/Microsoft_Office_Teams_%282018%E2%80%93present%29.svg/120px-Microsoft_Office_Teams_%282018%E2%80%93present%29.svg.png",
		Scopes:           []string{"ChannelMessage.Read.All", "Channel.ReadBasic.All", "Files.Read.All"},
		SupportedObjects: []string{"messages", "channels", "attachments"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 60, BurstSize: 10},
		Capabilities:     p.Capabilities(),
	}
}

func (p *TeamsProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsWebhook:     true,
		SupportsIncremental: true,
		SupportsAttachments: true,
		SupportsChannels:    true,
		SupportsUsers:       true,
	}
}

func (p *TeamsProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if t, ok := cfg.Config["tenant_id"].(string); ok {
		p.tenant = t
	}
	return nil
}

func (p *TeamsProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "teams-stub-access-token"
	return nil
}

func (p *TeamsProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("teams: no access token")
	}
	return nil
}

func (p *TeamsProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "documents", NewCheckpoint: cp.CheckpointValue}, nil
}

func (p *TeamsProvider) SyncMessages(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	// Production: GET /teams/{id}/channels/{id}/messages with $filter=lastModifiedDateTime
	return &domain.SyncResult{ObjectType: "messages", NewCheckpoint: cp.CheckpointValue, ItemsTotal: 0}, nil
}

func (p *TeamsProvider) SyncChannels(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "channels", NewCheckpoint: cp.CheckpointValue, ItemsTotal: 0}, nil
}
