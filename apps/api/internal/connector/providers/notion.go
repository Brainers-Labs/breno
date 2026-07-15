package providers

import (
	"context"

	"company-brain/api/internal/connector/domain"
)

// NotionProvider integrates with Notion's API to sync pages and databases.
type NotionProvider struct {
	baseProvider
	token string
}

func NewNotionProvider() *NotionProvider { return &NotionProvider{} }

func (p *NotionProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "notion",
		DisplayName:      "Notion",
		Version:          "1.0.0",
		APIVersion:       "2022-06-28",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Notion pages, databases, and comments into the knowledge base.",
		LogoURL:          "https://www.notion.so/images/logo-ios.png",
		Scopes:           []string{"read_content", "read_user_without_email"},
		SupportedObjects: []string{"documents", "attachments"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 180, BurstSize: 10},
		Capabilities:     p.Capabilities(),
	}
}

func (p *NotionProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPAT:         true,
		SupportsPolling:     true,
		SupportsIncremental: true,
		SupportsAttachments: true,
	}
}

func (p *NotionProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *NotionProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	return NotImplementedError("notion")
}

func (p *NotionProvider) Validate(ctx context.Context) error {
	return NotImplementedError("notion")
}

func (p *NotionProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return nil, NotImplementedError("notion")
}
