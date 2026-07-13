package providers

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/connector/domain"
)

type SentryProvider struct {
	baseProvider
	token string
}

func NewSentryProvider() domain.ConnectorProvider {
	return &SentryProvider{}
}

func (p *SentryProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "sentry",
		DisplayName:      "Sentry",
		Version:          "1.0.0",
		APIVersion:       "v0",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Sentry active issue alerts and errors.",
		LogoURL:          "https://sentry.io/favicon.ico",
		Scopes:           []string{"event:read", "project:read"},
		SupportedObjects: []string{"issues"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 120, BurstSize: 10},
		Capabilities:     p.Capabilities(),
	}
}

func (p *SentryProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       false,
		SupportsPAT:         true,
		SupportsPolling:     true,
		SupportsIncremental: true,
	}
}

func (p *SentryProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *SentryProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "sentry-mock-token"
	return nil
}

func (p *SentryProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("sentry: no token configured")
	}
	return nil
}

func (p *SentryProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "documents", NewCheckpoint: cp.CheckpointValue}, nil
}

func (p *SentryProvider) SyncIssues(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	issues := []*domain.CanonicalIssue{
		{
			ExternalID:  "sentry-err-502",
			Title:       "HTTP 502 Bad Gateway on /api/v1/auth/login",
			Description: "Postgres connection pool exhausted. Max connections 100 exceeded by server requests.",
			Status:      "Unresolved",
			Priority:    "High",
			ReporterID:  "sentry-system",
			Labels:      []string{"database", "auth", "outage"},
			CreatedAt:   time.Now().Add(-15 * time.Minute),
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
