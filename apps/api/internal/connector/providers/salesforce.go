package providers

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/connector/domain"
)

type SalesforceProvider struct {
	baseProvider
	token string
}

func NewSalesforceProvider() domain.ConnectorProvider {
	return &SalesforceProvider{}
}

func (p *SalesforceProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "salesforce",
		DisplayName:      "Salesforce",
		Version:          "1.0.0",
		APIVersion:       "v58.0",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Salesforce accounts, opportunities, and case histories.",
		LogoURL:          "https://www.salesforce.com/content/dam/web/en_us/www/images/home/logo-salesforce.svg",
		Scopes:           []string{"api", "refresh_token"},
		SupportedObjects: []string{"documents"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 120, BurstSize: 15},
		Capabilities:     p.Capabilities(),
	}
}

func (p *SalesforceProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsIncremental: true,
	}
}

func (p *SalesforceProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *SalesforceProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "salesforce-mock-token"
	return nil
}

func (p *SalesforceProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("salesforce: no token configured")
	}
	return nil
}

func (p *SalesforceProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	docs := []*domain.CanonicalDocument{
		{
			ExternalID:  "sf-opp-001",
			Title:       "Acme Corp Enterprise Deal",
			Content:     "Opportunity: Acme Corp Expansion\nStage: Negotiation\nAmount: $150,000\nPrimary Contact: John Doe\nOwner: Alice Smith",
			ContentType: "text/plain",
			Author:      "Alice Smith",
			UpdatedAt:   time.Now().Add(-12 * time.Hour),
		},
	}
	return &domain.SyncResult{
		ObjectType:    "documents",
		Documents:     docs,
		NewCheckpoint: time.Now().Format(time.RFC3339),
		ItemsTotal:    len(docs),
	}, nil
}
