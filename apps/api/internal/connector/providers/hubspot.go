package providers

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/connector/domain"
)

type HubSpotProvider struct {
	baseProvider
	token string
}

func NewHubSpotProvider() domain.ConnectorProvider {
	return &HubSpotProvider{}
}

func (p *HubSpotProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "hubspot",
		DisplayName:      "HubSpot",
		Version:          "1.0.0",
		APIVersion:       "v3",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync HubSpot contacts, deals, and support tickets.",
		LogoURL:          "https://www.hubspot.com/hubfs/HubSpot_Logos/HubSpot-Logo-Corporate-Color.svg",
		Scopes:           []string{"contacts", "deals", "tickets"},
		SupportedObjects: []string{"documents"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 100, BurstSize: 10},
		Capabilities:     p.Capabilities(),
	}
}

func (p *HubSpotProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsIncremental: true,
	}
}

func (p *HubSpotProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *HubSpotProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "hubspot-mock-token"
	return nil
}

func (p *HubSpotProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("hubspot: no token configured")
	}
	return nil
}

func (p *HubSpotProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	docs := []*domain.CanonicalDocument{
		{
			ExternalID:  "hs-deal-001",
			Title:       "Globex Corp Renewal",
			Content:     "Deal: Globex Corp SaaS Renewal\nStage: Closed Won\nAmount: $75,000\nPrimary Contact: Richard Hendricks\nOwner: Bob Jones",
			ContentType: "text/plain",
			Author:      "Bob Jones",
			UpdatedAt:   time.Now().Add(-2 * time.Hour),
		},
	}
	return &domain.SyncResult{
		ObjectType:    "documents",
		Documents:     docs,
		NewCheckpoint: time.Now().Format(time.RFC3339),
		ItemsTotal:    len(docs),
	}, nil
}
