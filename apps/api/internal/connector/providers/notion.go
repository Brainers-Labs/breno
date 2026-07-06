package providers

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/connector/domain"
)

// NotionProvider integrates with Notion's API to sync pages and databases.
type NotionProvider struct {
	baseProvider
	token string
}

func NewNotionProvider() *NotionProvider { return &NotionProvider{} }

func (p *NotionProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "notion",
		DisplayName:      "Notion",
		Version:          "1.0.0",
		APIVersion:       "2022-06-28",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Notion pages, databases, and comments into the knowledge base.",
		LogoURL:          "https://www.notion.so/images/logo-ios.png",
		Scopes:           []string{"read_content", "read_user_without_email"},
		SupportedObjects: []string{"documents", "attachments"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 180, BurstSize: 10},
		Capabilities:     p.Capabilities(),
	}
}

func (p *NotionProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPAT:         true,
		SupportsPolling:     true,
		SupportsIncremental: true,
		SupportsAttachments: true,
	}
}

func (p *NotionProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *NotionProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "notion-stub-token"
	return nil
}

func (p *NotionProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("notion: no token configured")
	}
	return nil
}

func (p *NotionProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	// Production: call Notion search API with filter last_edited_time >= checkpoint
	pages := []*domain.CanonicalWikiPage{
		{
			ExternalID: "notion-page-001",
			Title:      "Engineering Handbook",
			Content:    "# Engineering Handbook\n\nThis page outlines our engineering practices...",
			SpaceKey:   "engineering",
			AuthorID:   "user-001",
			CreatedAt:  time.Now().Add(-24 * time.Hour),
			UpdatedAt:  time.Now(),
		},
	}
	docs := make([]*domain.CanonicalDocument, 0, len(pages))
	for _, pg := range pages {
		docs = append(docs, &domain.CanonicalDocument{
			ExternalID:  pg.ExternalID,
			Title:       pg.Title,
			Content:     pg.Content,
			ContentType: "text/markdown",
			Author:      pg.AuthorID,
			UpdatedAt:   pg.UpdatedAt,
		})
	}
	return &domain.SyncResult{
		ObjectType:    "documents",
		Documents:     docs,
		NewCheckpoint: time.Now().Format(time.RFC3339),
		ItemsTotal:    len(docs),
	}, nil
}
