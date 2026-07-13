package providers

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/connector/domain"
)

type DatadogProvider struct {
	baseProvider
	token string
}

func NewDatadogProvider() domain.ConnectorProvider {
	return &DatadogProvider{}
}

func (p *DatadogProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "datadog",
		DisplayName:      "Datadog",
		Version:          "1.0.0",
		APIVersion:       "v1",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Datadog active monitor alerts and system incidents.",
		LogoURL:          "https://img.datadoghq.com/favicon.ico",
		Scopes:           []string{"monitors_read"},
		SupportedObjects: []string{"issues"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 120, BurstSize: 10},
		Capabilities:     p.Capabilities(),
	}
}

func (p *DatadogProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       false,
		SupportsPAT:         true,
		SupportsPolling:     true,
		SupportsIncremental: true,
	}
}

func (p *DatadogProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *DatadogProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "datadog-mock-token"
	return nil
}

func (p *DatadogProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("datadog: no token configured")
	}
	return nil
}

func (p *DatadogProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "documents", NewCheckpoint: cp.CheckpointValue}, nil
}

func (p *DatadogProvider) SyncIssues(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	issues := []*domain.CanonicalIssue{
		{
			ExternalID:  "dd-monitor-8812",
			Title:       "High Latency Alert - API Gateway",
			Description: "API Gateway average response time is 1250ms (threshold > 500ms over 5m window).",
			Status:      "Triggered",
			Priority:    "Medium",
			ReporterID:  "datadog-system",
			Labels:      []string{"latency", "performance"},
			CreatedAt:   time.Now().Add(-10 * time.Minute),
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
