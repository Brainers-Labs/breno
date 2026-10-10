package providers

import (
	"context"
	"fmt"

	"company-brain/api/internal/connector/domain"
)

// SharePointProvider syncs a SharePoint site's default document library via
// Microsoft Graph's delta query — the same mechanism and shared
// CONNECTOR_MICROSOFT_* app as Teams/OneDrive/Outlook, scoped to one site's
// drive instead of a personal /me/drive.
//
// Configuration keys:
//   - "site_id": the Graph site identifier, e.g.
//     "contoso.sharepoint.com,11111111-1111-1111-1111-111111111111,22222222-2222-2222-2222-222222222222"
//     (required) — resolve it via GET /sites/{hostname}:/{site-path}
//
// Credential payload: {"token": "...", "refresh_token": "..."} — written by
// the OAuth callback (internal/connector/interfaces.ConnectorHandler.Callback).
type SharePointProvider struct {
	baseProvider
	siteID string
	graph  *msGraphClient
}

func NewSharePointProvider() *SharePointProvider { return &SharePointProvider{} }

func (p *SharePointProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "sharepoint",
		DisplayName:      "SharePoint",
		Version:          "1.0.0",
		APIVersion:       "v1.0",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync SharePoint document libraries and lists.",
		LogoURL:          "https://upload.wikimedia.org/wikipedia/commons/thumb/e/e1/Microsoft_Office_SharePoint_%282019%E2%80%93present%29.svg/120px-Microsoft_Office_SharePoint_%282019%E2%80%93present%29.svg.png",
		Scopes:           []string{"Sites.Read.All", "Files.Read.All"},
		SupportedObjects: []string{"documents"},
		// Microsoft Graph meters the SharePoint/OneDrive service as one
		// 1,250-RU-per-minute pool per app per tenant, and this provider
		// divides it the same way OneDriveProvider does (~2 RU per call).
		RateLimits:   domain.RateLimitConfig{RequestsPerMin: 500, BurstSize: 10},
		Capabilities: p.Capabilities(),
		Implemented:  true,
	}
}

func (p *SharePointProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsIncremental: true,
		SupportsAttachments: true,
		IngestKinds:         []string{"documents"},
		DeletionSync:        true,
	}
}

// Initialize deliberately does not require site_id: a connector created
// through the OAuth flow reaches Connected with a valid token but no config
// yet (see GitHubProvider.Initialize for the same reasoning). SyncDocuments
// enforces it once a sync is actually attempted.
func (p *SharePointProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if cfg == nil || cfg.Config == nil {
		return nil
	}
	if siteID, ok := cfg.Config["site_id"].(string); ok {
		p.siteID = siteID
	}
	return nil
}

func (p *SharePointProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	payload, err := parseMSOAuthCredential(cred, "sharepoint")
	if err != nil {
		return err
	}
	p.graph = newMSGraphClient(payload.Token)
	return nil
}

// Validate only proves the token itself is good — it deliberately does not
// depend on site_id (which may not be set yet right after an OAuth
// connect), matching Teams/OneDrive/Outlook's Validate.
func (p *SharePointProvider) Validate(ctx context.Context) error {
	if p.graph == nil {
		return fmt.Errorf("sharepoint: no token configured")
	}
	var me struct{ ID string }
	return p.graph.get(ctx, "/me", &me)
}

func (p *SharePointProvider) RefreshCredentials(ctx context.Context, cred *domain.ConnectorCredential) (*domain.ConnectorCredential, error) {
	return refreshMSCredential(ctx, cred)
}

// SyncDocuments walks the site's default document library delta feed —
// identical logic to OneDriveProvider.SyncDocuments, scoped to
// /sites/{id}/drive instead of /me/drive.
func (p *SharePointProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	if p.siteID == "" {
		return nil, fmt.Errorf(`sharepoint: no site configured yet — set one via PUT /connectors/{id}/config with {"config":{"site_id":"..."}}`)
	}
	path := cp.CheckpointValue
	if path == "" {
		path = "/sites/" + p.siteID + "/drive/root/delta"
	}

	var docs []*domain.CanonicalDocument
	var deleted []string
	var skipped int
	nextLink := path
	deltaLink := cp.CheckpointValue
	const maxPages = 5

	for page := 0; page < maxPages && nextLink != ""; page++ {
		var result struct {
			Value    []driveItem `json:"value"`
			NextLink string      `json:"@odata.nextLink"`
			Delta    string      `json:"@odata.deltaLink"`
		}
		if err := p.graph.get(ctx, nextLink, &result); err != nil {
			return nil, fmt.Errorf("sharepoint: delta query: %w", err)
		}

		for _, item := range result.Value {
			if item.isDeleted() {
				deleted = append(deleted, "sharepoint-"+item.ID) // tombstone
				continue
			}
			if item.File == nil {
				continue
			}
			if !isTextLikeName(item.Name) || item.AdditionalDownloadURLKey == "" {
				skipped++
				continue
			}
			content, err := p.graph.download(ctx, item.AdditionalDownloadURLKey, 5<<20)
			if err != nil {
				skipped++
				continue
			}
			docs = append(docs, driveDocument("sharepoint-", item, content, map[string]string{"site_id": p.siteID}))
		}

		if result.Delta != "" {
			deltaLink = result.Delta
		}
		nextLink = result.NextLink
	}

	return &domain.SyncResult{
		ObjectType:    "documents",
		Documents:     docs,
		NewCheckpoint: deltaLink,
		ItemsTotal:    len(docs),
		ItemsSkipped:  skipped,
		Deleted:       deleted,
	}, nil
}
