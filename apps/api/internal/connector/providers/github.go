package providers

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/connector/domain"
)

// GitHubProvider syncs repositories, commits, issues, and pull requests from GitHub.
type GitHubProvider struct {
	baseProvider
	token string
	org   string
}

func NewGitHubProvider() *GitHubProvider { return &GitHubProvider{} }

func (p *GitHubProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "github",
		DisplayName:      "GitHub",
		Version:          "1.0.0",
		APIVersion:       "2022-11-28",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync GitHub repositories, commits, issues, and pull requests.",
		LogoURL:          "https://github.githubassets.com/images/modules/logos_page/GitHub-Mark.png",
		Scopes:           []string{"repo", "read:org", "read:user"},
		SupportedObjects: []string{"repositories", "issues", "commits", "comments"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 30, RequestsPerDay: 5000, BurstSize: 5},
		Capabilities:     p.Capabilities(),
	}
}

func (p *GitHubProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsPAT:          true,
		SupportsOAuth:        true,
		SupportsPolling:      true,
		SupportsWebhook:      true,
		SupportsIncremental:  true,
		SupportsDeleteEvents: true,
	}
}

func (p *GitHubProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if o, ok := cfg.Config["organization"].(string); ok {
		p.org = o
	}
	return nil
}

func (p *GitHubProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "ghp-stub-token"
	return nil
}

func (p *GitHubProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("github: no token configured")
	}
	return nil
}

func (p *GitHubProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	// README files and wiki pages are surfaced as documents
	return &domain.SyncResult{ObjectType: "documents", NewCheckpoint: cp.CheckpointValue}, nil
}

func (p *GitHubProvider) SyncRepositories(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	// Production: GET /orgs/{org}/repos with since=checkpoint_cursor
	return &domain.SyncResult{
		ObjectType:    "repositories",
		NewCheckpoint: fmt.Sprintf("%d", time.Now().Unix()),
		ItemsTotal:    0,
	}, nil
}

func (p *GitHubProvider) SyncIssues(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	// Production: GET /repos/{owner}/{repo}/issues with since=checkpoint_cursor
	issues := []*domain.CanonicalIssue{
		{
			ExternalID:  "gh-issue-42",
			Title:       "Add semantic search for graph queries",
			Description: "We need to support fuzzy matching on graph entity labels.",
			Status:      "open",
			Priority:    "high",
			ReporterID:  "user-001",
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
