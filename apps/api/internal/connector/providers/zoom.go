package providers

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/connector/domain"
)

type ZoomProvider struct {
	baseProvider
	token string
}

func NewZoomProvider() domain.ConnectorProvider {
	return &ZoomProvider{}
}

func (p *ZoomProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "zoom",
		DisplayName:      "Zoom",
		Version:          "1.0.0",
		APIVersion:       "v2",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Zoom cloud recordings and meeting transcripts.",
		LogoURL:          "https://zoom.us/favicon.ico",
		Scopes:           []string{"recording:read"},
		SupportedObjects: []string{"documents"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 120, BurstSize: 10},
		Capabilities:     p.Capabilities(),
	}
}

func (p *ZoomProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsIncremental: true,
	}
}

func (p *ZoomProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *ZoomProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "zoom-mock-token"
	return nil
}

func (p *ZoomProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("zoom: no token configured")
	}
	return nil
}

func (p *ZoomProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	docs := []*domain.CanonicalDocument{
		{
			ExternalID:  "zoom-rec-8002",
			Title:       "Engineering Architecture Review — 2026-07-13",
			Content:     "Meeting Transcript Snippet:\n[00:01:23] Jane Doe: We are migrating the database to Neo4j to leverage relationships.\n[00:02:45] John Smith: That makes sense. Let's start the schema transition next sprint.",
			ContentType: "text/plain",
			Author:      "Jane Doe",
			UpdatedAt:   time.Now().Add(-1 * time.Hour),
		},
	}
	return &domain.SyncResult{
		ObjectType:    "documents",
		Documents:     docs,
		NewCheckpoint: time.Now().Format(time.RFC3339),
		ItemsTotal:    len(docs),
	}, nil
}
