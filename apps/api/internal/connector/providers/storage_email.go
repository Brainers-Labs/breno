package providers

import (
	"context"
	"fmt"

	"company-brain/api/internal/connector/domain"
)

// OneDriveProvider syncs OneDrive files and SharePoint document libraries.
type OneDriveProvider struct {
	baseProvider
	token  string
	tenant string
}

func NewOneDriveProvider() *OneDriveProvider { return &OneDriveProvider{} }

func (p *OneDriveProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "onedrive",
		DisplayName:      "OneDrive",
		Version:          "1.0.0",
		APIVersion:       "v1.0",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync OneDrive and SharePoint files into the knowledge base.",
		LogoURL:          "https://upload.wikimedia.org/wikipedia/commons/thumb/3/3c/Microsoft_Office_OneDrive_%282019%E2%80%93present%29.svg/120px-Microsoft_Office_OneDrive_%282019%E2%80%93present%29.svg.png",
		Scopes:           []string{"Files.Read.All", "Sites.Read.All"},
		SupportedObjects: []string{"documents", "attachments"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 60, BurstSize: 10},
		Capabilities:     p.Capabilities(),
	}
}

func (p *OneDriveProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:        true,
		SupportsPolling:      true,
		SupportsIncremental:  true,
		SupportsAttachments:  true,
		SupportsDeleteEvents: true,
	}
}

func (p *OneDriveProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if t, ok := cfg.Config["tenant_id"].(string); ok {
		p.tenant = t
	}
	return nil
}

func (p *OneDriveProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "onedrive-stub-token"
	return nil
}

func (p *OneDriveProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("onedrive: no access token")
	}
	return nil
}

func (p *OneDriveProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	// Production: GET /me/drive/delta?token=cp.CheckpointValue
	return &domain.SyncResult{ObjectType: "documents", NewCheckpoint: "onedrive-delta-token-002", ItemsTotal: 0}, nil
}

// ---- Dropbox ----

// DropboxProvider syncs Dropbox files and paper documents.
type DropboxProvider struct {
	baseProvider
	token string
}

func NewDropboxProvider() *DropboxProvider { return &DropboxProvider{} }

func (p *DropboxProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "dropbox",
		DisplayName:      "Dropbox",
		Version:          "1.0.0",
		APIVersion:       "2",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Dropbox files and Dropbox Paper documents.",
		LogoURL:          "https://cfl.dropboxstatic.com/static/images/logo_catalog/dropbox_logo_m1.svg",
		Scopes:           []string{"files.content.read", "files.metadata.read"},
		SupportedObjects: []string{"documents"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 150, BurstSize: 20},
		Capabilities:     p.Capabilities(),
	}
}

func (p *DropboxProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsIncremental: true,
		SupportsAttachments: true,
	}
}

func (p *DropboxProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *DropboxProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "dropbox-stub-token"
	return nil
}

func (p *DropboxProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("dropbox: no access token")
	}
	return nil
}

func (p *DropboxProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	// Production: call /2/files/list_folder/continue with cursor=cp.CheckpointValue
	return &domain.SyncResult{ObjectType: "documents", NewCheckpoint: "dropbox-cursor-002", ItemsTotal: 0}, nil
}

// ---- Gmail ----

// GmailProvider syncs Gmail emails and attachments.
type GmailProvider struct {
	baseProvider
	token string
}

func NewGmailProvider() *GmailProvider { return &GmailProvider{} }

func (p *GmailProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "gmail",
		DisplayName:      "Gmail",
		Version:          "1.0.0",
		APIVersion:       "v1",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Gmail emails and attachments into the knowledge base.",
		LogoURL:          "https://ssl.gstatic.com/ui/v1/icons/mail/rfr/gmail.ico",
		Scopes:           []string{"https://www.googleapis.com/auth/gmail.readonly"},
		SupportedObjects: []string{"messages", "attachments"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 250, BurstSize: 50},
		Capabilities:     p.Capabilities(),
	}
}

func (p *GmailProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsIncremental: true,
		SupportsAttachments: true,
		SupportsWebhook:     true,
	}
}

func (p *GmailProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *GmailProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "gmail-stub-access-token"
	return nil
}

func (p *GmailProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("gmail: no access token")
	}
	return nil
}

func (p *GmailProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "documents", NewCheckpoint: cp.CheckpointValue}, nil
}

func (p *GmailProvider) SyncMessages(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	// Production: GET /gmail/v1/users/me/messages?q=after:checkpoint_date
	return &domain.SyncResult{ObjectType: "messages", NewCheckpoint: cp.CheckpointValue, ItemsTotal: 0}, nil
}

// ---- Outlook ----

// OutlookProvider syncs Outlook emails and calendar items.
type OutlookProvider struct {
	baseProvider
	token string
}

func NewOutlookProvider() *OutlookProvider { return &OutlookProvider{} }

func (p *OutlookProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "outlook",
		DisplayName:      "Outlook",
		Version:          "1.0.0",
		APIVersion:       "v1.0",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Outlook emails and calendar into the knowledge base.",
		LogoURL:          "https://upload.wikimedia.org/wikipedia/commons/thumb/d/df/Microsoft_Office_Outlook_%282018%E2%80%93present%29.svg/120px-Microsoft_Office_Outlook_%282018%E2%80%93present%29.svg.png",
		Scopes:           []string{"Mail.Read", "Calendars.Read"},
		SupportedObjects: []string{"messages"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 60, BurstSize: 10},
		Capabilities:     p.Capabilities(),
	}
}

func (p *OutlookProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsIncremental: true,
		SupportsWebhook:     true,
	}
}

func (p *OutlookProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *OutlookProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	p.token = "outlook-stub-token"
	return nil
}

func (p *OutlookProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("outlook: no access token")
	}
	return nil
}

func (p *OutlookProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "documents", NewCheckpoint: cp.CheckpointValue}, nil
}

func (p *OutlookProvider) SyncMessages(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	// Production: GET /me/mailFolders/inbox/messages?$filter=receivedDateTime ge checkpoint
	return &domain.SyncResult{ObjectType: "messages", NewCheckpoint: cp.CheckpointValue, ItemsTotal: 0}, nil
}
