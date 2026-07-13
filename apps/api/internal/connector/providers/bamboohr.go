package providers

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/connector/domain"
)

type BambooHRProvider struct {
	baseProvider
	token string
}

func NewBambooHRProvider() domain.ConnectorProvider {
	return &BambooHRProvider{}
}

func (p *BambooHRProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "bamboohr",
		DisplayName:      "BambooHR",
		Version:          "1.0.0",
		APIVersion:       "v1",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync BambooHR employee directories, roles, and reporting lines.",
		LogoURL:          "https://www.bamboohr.com/favicon.ico",
		Scopes:           []string{"directory"},
		SupportedObjects: []string{"documents"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 120, BurstSize: 10},
		Capabilities:     p.Capabilities(),
	}
}

func (p *BambooHRProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       false,
		SupportsPAT:         true,
		SupportsPolling:     true,
		SupportsIncremental: false,
	}
}

func (p *BambooHRProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *BambooHRProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "bamboohr-mock-token"
	return nil
}

func (p *BambooHRProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("bamboohr: no token configured")
	}
	return nil
}

func (p *BambooHRProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	docs := []*domain.CanonicalDocument{
		{
			ExternalID:  "user-bhr-001",
			Title:       "Employee Profile: Jane Doe",
			Content:     "Name: Jane Doe\nEmail: jane.doe@company.com\nRole: Lead Architect\nStatus: Active\nDepartment: Engineering",
			ContentType: "text/plain",
			Author:      "HR System",
			UpdatedAt:   time.Now().Add(-12 * time.Hour),
		},
		{
			ExternalID:  "user-bhr-002",
			Title:       "Employee Profile: John Smith",
			Content:     "Name: John Smith\nEmail: john.smith@company.com\nRole: Security Engineer\nStatus: Active\nDepartment: Security",
			ContentType: "text/plain",
			Author:      "HR System",
			UpdatedAt:   time.Now().Add(-24 * time.Hour),
		},
	}
	return &domain.SyncResult{
		ObjectType:    "documents",
		Documents:     docs,
		NewCheckpoint: time.Now().Format(time.RFC3339),
		ItemsTotal:    len(docs),
	}, nil
}
