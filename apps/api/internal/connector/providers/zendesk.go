package providers

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/connector/domain"
)

type ZendeskProvider struct {
	baseProvider
	token string
}

func NewZendeskProvider() domain.ConnectorProvider {
	return &ZendeskProvider{}
}

func (p *ZendeskProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "zendesk",
		DisplayName:      "Zendesk",
		Version:          "1.0.0",
		APIVersion:       "v2",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Zendesk support tickets and knowledge base articles.",
		LogoURL:          "https://assets.zendesk.com/images/logos/v2/zendesk.svg",
		Scopes:           []string{"read:tickets", "read:helpcenter"},
		SupportedObjects: []string{"documents", "issues", "comments"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 200, BurstSize: 20},
		Capabilities:     p.Capabilities(),
	}
}

func (p *ZendeskProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsIncremental: true,
	}
}

func (p *ZendeskProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *ZendeskProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "zendesk-mock-token"
	return nil
}

func (p *ZendeskProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("zendesk: no token configured")
	}
	return nil
}

func (p *ZendeskProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	docs := []*domain.CanonicalDocument{
		{
			ExternalID:  "zd-kb-001",
			Title:       "How to Reset VPN Password",
			Content:     "# How to Reset VPN Password\n\nTo reset your VPN password, navigate to the Okta Portal and click on reset credentials...",
			ContentType: "text/markdown",
			Author:      "Helpdesk Admin",
			UpdatedAt:   time.Now().Add(-48 * time.Hour),
		},
	}
	return &domain.SyncResult{
		ObjectType:    "documents",
		Documents:     docs,
		NewCheckpoint: time.Now().Format(time.RFC3339),
		ItemsTotal:    len(docs),
	}, nil
}

func (p *ZendeskProvider) SyncIssues(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	issues := []*domain.CanonicalIssue{
		{
			ExternalID:  "zd-ticket-1002",
			Title:       "VPN Connection Dropouts in EMEA",
			Description: "Several users report that their VPN drops connection every 15 minutes while accessing EMEA servers.",
			Status:      "Open",
			Priority:    "Urgent",
			ReporterID:  "user-002",
			Labels:      []string{"network", "infra"},
			CreatedAt:   time.Now().Add(-2 * time.Hour),
			UpdatedAt:   time.Now(),
		},
	}
	return &domain.SyncResult{
		ObjectType:    "issues",
		Issues:        issues,
		NewCheckpoint: time.Now().Format(time.RFC3339),
		ItemsTotal:    len(issues),
	}, nil
}
