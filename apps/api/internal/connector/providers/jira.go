package providers

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/connector/domain"
)

// JiraProvider syncs issues, sprints, and projects from Atlassian Jira.
type JiraProvider struct {
	baseProvider
	token   string
	baseURL string
}

func NewJiraProvider() *JiraProvider { return &JiraProvider{} }

func (p *JiraProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "jira",
		DisplayName:      "Jira",
		Version:          "1.0.0",
		APIVersion:       "3",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Jira issues, sprints, and project documentation into the knowledge base.",
		LogoURL:          "https://wac-cdn.atlassian.com/assets/img/favicons/atlassian/favicon.png",
		Scopes:           []string{"read:jira-work", "read:jira-user"},
		SupportedObjects: []string{"issues", "comments"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 60, BurstSize: 10},
		Capabilities:     p.Capabilities(),
	}
}

func (p *JiraProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPAT:         true,
		SupportsPolling:     true,
		SupportsIncremental: true,
		SupportsWebhook:     true,
	}
}

func (p *JiraProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if u, ok := cfg.Config["base_url"].(string); ok {
		p.baseURL = u
	}
	return nil
}

func (p *JiraProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "jira-stub-token"
	return nil
}

func (p *JiraProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("jira: no token configured")
	}
	return nil
}

func (p *JiraProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "documents", NewCheckpoint: cp.CheckpointValue}, nil
}

func (p *JiraProvider) SyncIssues(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	// Production: call /rest/api/3/search with JQL updated >= cp.CheckpointValue
	issues := []*domain.CanonicalIssue{
		{
			ExternalID:  "BRAIN-101",
			Title:       "Implement connector framework",
			Description: "Build the generic connector framework for enterprise integrations.",
			Status:      "In Progress",
			Priority:    "High",
			ReporterID:  "user-001",
			Labels:      []string{"platform", "integration"},
			CreatedAt:   time.Now().Add(-72 * time.Hour),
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
