package providers

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/connector/domain"
)

// GoogleDriveProvider syncs files and folders from Google Drive.
type GoogleDriveProvider struct {
	baseProvider
	accessToken string
	changeToken string
}

func NewGoogleDriveProvider() *GoogleDriveProvider { return &GoogleDriveProvider{} }

func (p *GoogleDriveProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "google_drive",
		DisplayName:      "Google Drive",
		Version:          "1.0.0",
		APIVersion:       "v3",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync documents, spreadsheets, and presentations from Google Drive.",
		LogoURL:          "https://ssl.gstatic.com/images/branding/product/1x/drive_2020q4_48dp.png",
		Scopes:           []string{"https://www.googleapis.com/auth/drive.readonly"},
		SupportedObjects: []string{"documents", "attachments"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 300, RequestsPerDay: 1000000, BurstSize: 50},
		Capabilities:     p.Capabilities(),
	}
}

func (p *GoogleDriveProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:        true,
		SupportsPolling:      true,
		SupportsWebhook:      true,
		SupportsIncremental:  true,
		SupportsAttachments:  true,
		SupportsDeleteEvents: true,
	}
}

func (p *GoogleDriveProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *GoogleDriveProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.accessToken = "gdrive-stub-access-token"
	return nil
}

func (p *GoogleDriveProvider) Validate(ctx context.Context) error {
	if p.accessToken == "" {
		return fmt.Errorf("google_drive: no access token")
	}
	return nil
}

func (p *GoogleDriveProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	// Production: call Drive files.list with pageToken=cp.CheckpointValue
	docs := []*domain.CanonicalDocument{
		{
			ExternalID:  "gdrive-file-001",
			Title:       "Company OKRs Q3 2025.docx",
			Content:     "Q3 Objectives and Key Results...",
			ContentType: "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
			Author:      "ceo@company.com",
			UpdatedAt:   time.Now(),
		},
	}
	return &domain.SyncResult{
		ObjectType:    "documents",
		Documents:     docs,
		NewCheckpoint: "gdrive-page-token-002",
		ItemsTotal:    len(docs),
	}, nil
}
