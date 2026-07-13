package providers

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/connector/domain"
)

type SharePointProvider struct {
	baseProvider
	token string
}

func NewSharePointProvider() domain.ConnectorProvider {
	return &SharePointProvider{}
}

func (p *SharePointProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "sharepoint",
		DisplayName:      "SharePoint",
		Version:          "1.0.0",
		APIVersion:       "v1.0",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync SharePoint document libraries and internal sites.",
		LogoURL:          "https://www.microsoft.com/en-us/microsoft-365/blog/wp-content/uploads/sites/2/2019/04/SharePoint-Logo.png",
		Scopes:           []string{"Sites.Read.All", "Files.Read.All"},
		SupportedObjects: []string{"documents"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 150, BurstSize: 15},
		Capabilities:     p.Capabilities(),
	}
}

func (p *SharePointProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsIncremental: true,
	}
}

func (p *SharePointProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *SharePointProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "sharepoint-mock-token"
	return nil
}

func (p *SharePointProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("sharepoint: no token configured")
	}
	return nil
}

func (p *SharePointProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	docs := []*domain.CanonicalDocument{
		{
			ExternalID:  "sp-doc-909",
			Title:       "Data Retention Policy 2026",
			Content:     "Standard Data Retention Policy:\n1. All user chat logs are retained for 1 year.\n2. Engineering documents are retained for 7 years.",
			ContentType: "text/plain",
			Author:      "Compliance Officer",
			UpdatedAt:   time.Now().Add(-10 * 24 * time.Hour),
		},
	}
	return &domain.SyncResult{
		ObjectType:    "documents",
		Documents:     docs,
		NewCheckpoint: time.Now().Format(time.RFC3339),
		ItemsTotal:    len(docs),
	}, nil
}
