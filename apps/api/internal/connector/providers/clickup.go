package providers

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/connector/domain"
)

type ClickUpProvider struct {
	baseProvider
	token string
}

func NewClickUpProvider() domain.ConnectorProvider {
	return &ClickUpProvider{}
}

func (p *ClickUpProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "clickup",
		DisplayName:      "ClickUp",
		Version:          "1.0.0",
		APIVersion:       "v2",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync ClickUp tasks, documents, and sprints.",
		LogoURL:          "https://clickup.com/assets/brand/logo-clickup-corporate.svg",
		Scopes:           []string{"read"},
		SupportedObjects: []string{"issues", "comments"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 120, BurstSize: 10},
		Capabilities:     p.Capabilities(),
	}
}

func (p *ClickUpProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsIncremental: true,
	}
}

func (p *ClickUpProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *ClickUpProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "clickup-mock-token"
	return nil
}

func (p *ClickUpProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("clickup: no token configured")
	}
	return nil
}

func (p *ClickUpProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "documents", NewCheckpoint: cp.CheckpointValue}, nil
}

func (p *ClickUpProvider) SyncIssues(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	issues := []*domain.CanonicalIssue{
		{
			ExternalID:  "clickup-task-552",
			Title:       "Set up OAuth flow for custom providers",
			Description: "Configure client secret storage and refresh token handlers in Postgres.",
			Status:      "Done",
			Priority:    "High",
			ReporterID:  "user-001",
			Labels:      []string{"backend", "auth"},
			CreatedAt:   time.Now().Add(-7 * 24 * time.Hour),
			UpdatedAt:   time.Now().Add(-2 * time.Hour),
		},
	}
	return &domain.SyncResult{
		ObjectType:    "issues",
		Issues:        issues,
		NewCheckpoint: time.Now().Format(time.RFC3339),
		ItemsTotal:    len(issues),
	}, nil
}
