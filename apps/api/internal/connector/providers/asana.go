package providers

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/connector/domain"
)

type AsanaProvider struct {
	baseProvider
	token string
}

func NewAsanaProvider() domain.ConnectorProvider {
	return &AsanaProvider{}
}

func (p *AsanaProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "asana",
		DisplayName:      "Asana",
		Version:          "1.0.0",
		APIVersion:       "v1",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Asana tasks, projects, and portfolios.",
		LogoURL:          "https://assets.asana.biz/transform/a67cfbb0-bb3d-4952-9df7-ee2c38d38706/asana-logo-png",
		Scopes:           []string{"default"},
		SupportedObjects: []string{"issues", "comments"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 150, BurstSize: 15},
		Capabilities:     p.Capabilities(),
	}
}

func (p *AsanaProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsIncremental: true,
	}
}

func (p *AsanaProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *AsanaProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "asana-mock-token"
	return nil
}

func (p *AsanaProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("asana: no token configured")
	}
	return nil
}

func (p *AsanaProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "documents", NewCheckpoint: cp.CheckpointValue}, nil
}

func (p *AsanaProvider) SyncIssues(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	issues := []*domain.CanonicalIssue{
		{
			ExternalID:  "asana-task-901",
			Title:       "Finalise GDPR Policy Review",
			Description: "Review the data privacy policy changes and sign off before the external audit.",
			Status:      "In Progress",
			Priority:    "Medium",
			ReporterID:  "user-003",
			Labels:      []string{"legal", "compliance"},
			CreatedAt:   time.Now().Add(-48 * time.Hour),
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
