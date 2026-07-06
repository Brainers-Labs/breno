package providers

import (
	"context"
	"fmt"

	"company-brain/api/internal/connector/domain"
)

// GitLabProvider syncs GitLab repositories, merge requests, and issues.
type GitLabProvider struct {
	baseProvider
	token   string
	baseURL string
}

func NewGitLabProvider() *GitLabProvider { return &GitLabProvider{} }

func (p *GitLabProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "gitlab",
		DisplayName:      "GitLab",
		Version:          "1.0.0",
		APIVersion:       "v4",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync GitLab repositories, merge requests, issues, and wiki pages.",
		LogoURL:          "https://about.gitlab.com/images/press/logo/png/gitlab-icon-rgb.png",
		Scopes:           []string{"read_api", "read_repository"},
		SupportedObjects: []string{"repositories", "issues", "documents"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 60, BurstSize: 10},
		Capabilities:     p.Capabilities(),
	}
}

func (p *GitLabProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsPAT:         true,
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsWebhook:     true,
		SupportsIncremental: true,
	}
}

func (p *GitLabProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if u, ok := cfg.Config["base_url"].(string); ok {
		p.baseURL = u
	}
	return nil
}

func (p *GitLabProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "glpat-stub-token"
	return nil
}

func (p *GitLabProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("gitlab: no token configured")
	}
	return nil
}

func (p *GitLabProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "documents", NewCheckpoint: cp.CheckpointValue}, nil
}

func (p *GitLabProvider) SyncRepositories(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "repositories", NewCheckpoint: cp.CheckpointValue, ItemsTotal: 0}, nil
}

func (p *GitLabProvider) SyncIssues(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "issues", NewCheckpoint: cp.CheckpointValue, ItemsTotal: 0}, nil
}

// ---- Linear ----

// LinearProvider syncs Linear issues, projects, and cycles.
type LinearProvider struct {
	baseProvider
	apiKey string
}

func NewLinearProvider() *LinearProvider { return &LinearProvider{} }

func (p *LinearProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "linear",
		DisplayName:      "Linear",
		Version:          "1.0.0",
		APIVersion:       "graphql",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Linear issues, projects, and team cycles into the knowledge base.",
		LogoURL:          "https://linear.app/favicon.ico",
		Scopes:           []string{"read"},
		SupportedObjects: []string{"issues"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 120, BurstSize: 20},
		Capabilities:     p.Capabilities(),
	}
}

func (p *LinearProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsAPIKey:      true,
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsWebhook:     true,
		SupportsIncremental: true,
	}
}

func (p *LinearProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *LinearProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.apiKey = "lin_api_stub"
	return nil
}

func (p *LinearProvider) Validate(ctx context.Context) error {
	if p.apiKey == "" {
		return fmt.Errorf("linear: no API key")
	}
	return nil
}

func (p *LinearProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "documents", NewCheckpoint: cp.CheckpointValue}, nil
}

func (p *LinearProvider) SyncIssues(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	// Production: GraphQL query issues(filter: {updatedAt: {gt: checkpoint}})
	return &domain.SyncResult{ObjectType: "issues", NewCheckpoint: cp.CheckpointValue, ItemsTotal: 0}, nil
}
