package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"company-brain/api/internal/connector/domain"

	"github.com/golang-jwt/jwt/v5"
)

const (
	driveScope   = "https://www.googleapis.com/auth/drive.readonly"
	driveAPIBase = "https://www.googleapis.com/drive/v3"
	maxDriveDocs = 100     // files per batch; more batches while HasMore
	maxDriveByte = 2 << 20 // 2 MB text cap per file

	// Full listing for delete propagation: ids only, 1,000 per call. A
	// drive larger than the cap is not reconciled (never a partial diff).
	driveListPageSize = 1000
	maxDriveListPages = 25
)

// GoogleDriveProvider syncs files from Google Drive using a service account.
//
// Credential payload (ConnectorCredential.EncryptedPayload): the full
// service-account JSON key (client_email, private_key, token_uri). The
// service account only sees files/folders explicitly shared with its
// client_email — share the source folder with it.
//
// Configuration keys:
//   - "folder_id": optional Drive folder ID to scope the sync
type GoogleDriveProvider struct {
	baseProvider
	clientEmail string
	privateKey  string
	tokenURI    string
	folderID    string
	client      *http.Client

	mu          sync.Mutex
	accessToken string
	tokenExpiry time.Time
}

func NewGoogleDriveProvider() *GoogleDriveProvider {
	return &GoogleDriveProvider{client: &http.Client{Timeout: 45 * time.Second}}
}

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
		Scopes:           []string{driveScope},
		SupportedObjects: []string{"documents", "attachments"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 300, RequestsPerDay: 1000000, BurstSize: 50},
		Capabilities:     p.Capabilities(),
		Implemented:      true,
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
		IngestKinds:          []string{"documents"},
		DeletionSync:         true,
	}
}

func (p *GoogleDriveProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if cfg != nil && cfg.Config != nil {
		if f, ok := cfg.Config["folder_id"].(string); ok {
			p.folderID = f
		}
	}
	return nil
}

// Authenticate parses the service-account JSON key from the credential payload.
func (p *GoogleDriveProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	if cred == nil || len(cred.EncryptedPayload) == 0 {
		return fmt.Errorf("google_drive: no credential configured")
	}
	var sa struct {
		ClientEmail string `json:"client_email"`
		PrivateKey  string `json:"private_key"`
		TokenURI    string `json:"token_uri"`
	}
	if err := json.Unmarshal(cred.EncryptedPayload, &sa); err != nil {
		return fmt.Errorf("google_drive: invalid service-account payload: %w", err)
	}
	if sa.ClientEmail == "" || sa.PrivateKey == "" {
		return fmt.Errorf("google_drive: service-account key missing client_email/private_key")
	}
	if sa.TokenURI == "" {
		sa.TokenURI = "https://oauth2.googleapis.com/token"
	}
	p.clientEmail, p.privateKey, p.tokenURI = sa.ClientEmail, sa.PrivateKey, sa.TokenURI
	return nil
}

func (p *GoogleDriveProvider) Validate(ctx context.Context) error {
	if p.clientEmail == "" {
		return fmt.Errorf("google_drive: not authenticated")
	}
	if _, err := p.token(ctx); err != nil {
		return fmt.Errorf("google_drive: token exchange failed: %w", err)
	}
	return nil
}

// token returns a cached OAuth2 access token, exchanging a signed JWT
// assertion (RS256, service-account flow) when expired.
func (p *GoogleDriveProvider) token(ctx context.Context) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.accessToken != "" && time.Now().Before(p.tokenExpiry.Add(-2*time.Minute)) {
		return p.accessToken, nil
	}

	key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(p.privateKey))
	if err != nil {
		return "", fmt.Errorf("parse private key: %w", err)
	}
	now := time.Now()
	assertion, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss":   p.clientEmail,
		"scope": driveScope,
		"aud":   p.tokenURI,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	}).SignedString(key)
	if err != nil {
		return "", fmt.Errorf("sign assertion: %w", err)
	}

	form := url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
		"assertion":  {assertion},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.tokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := p.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token endpoint %d: %.300s", resp.StatusCode, string(body))
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tok); err != nil || tok.AccessToken == "" {
		return "", fmt.Errorf("token endpoint returned no access_token")
	}
	p.accessToken = tok.AccessToken
	p.tokenExpiry = time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second)
	return p.accessToken, nil
}

// SyncDocuments lists files modified since the checkpoint (RFC3339) and pulls
// text content: Google Docs are exported as text/plain; plain-text/markdown
// files are downloaded; other formats are skipped (metadata-only would add
// noise, not knowledge).
func (p *GoogleDriveProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	q := []string{"trashed = false"}
	if cp.CheckpointValue != "" {
		q = append(q, fmt.Sprintf("modifiedTime > '%s'", cp.CheckpointValue))
	}
	if p.folderID != "" {
		q = append(q, fmt.Sprintf("'%s' in parents", p.folderID))
	}
	params := url.Values{
		"q":                         {strings.Join(q, " and ")},
		"pageSize":                  {fmt.Sprint(maxDriveDocs)},
		"orderBy":                   {"modifiedTime"},
		"fields":                    {"files(id,name,mimeType,createdTime,modifiedTime,webViewLink,owners(emailAddress,displayName),lastModifyingUser(emailAddress,displayName))"},
		"supportsAllDrives":         {"true"},
		"includeItemsFromAllDrives": {"true"},
	}
	var list struct {
		Files []struct {
			ID           string      `json:"id"`
			Name         string      `json:"name"`
			MimeType     string      `json:"mimeType"`
			CreatedTime  time.Time   `json:"createdTime"`
			ModifiedTime time.Time   `json:"modifiedTime"`
			WebViewLink  string      `json:"webViewLink"`
			Owners       []driveUser `json:"owners"`
		} `json:"files"`
	}
	if err := p.getJSON(ctx, driveAPIBase+"/files?"+params.Encode(), &list); err != nil {
		return nil, fmt.Errorf("google_drive: files.list: %w", err)
	}

	newCheckpoint := cp.CheckpointValue
	var docs []*domain.CanonicalDocument
	var skipped int
	for _, f := range list.Files {
		if f.ModifiedTime.UTC().Format(time.RFC3339) > newCheckpoint {
			newCheckpoint = f.ModifiedTime.UTC().Format(time.RFC3339)
		}
		content, err := p.fileText(ctx, f.ID, f.MimeType)
		if err != nil || strings.TrimSpace(content) == "" {
			skipped++
			continue
		}
		author := ""
		if len(f.Owners) > 0 {
			author = f.Owners[0].name()
		}
		docs = append(docs, &domain.CanonicalDocument{
			ExternalID:  "gdrive-" + f.ID,
			Title:       f.Name,
			Content:     content,
			ContentType: "text/plain",
			Size:        int64(len(content)),
			SourceURL:   f.WebViewLink,
			Author:      author,
			Tags:        []string{"google_drive"},
			Metadata:    map[string]string{"mime_type": f.MimeType},
			CreatedAt:   f.CreatedTime,
			UpdatedAt:   f.ModifiedTime,
		})
	}

	res := &domain.SyncResult{
		ObjectType:    "documents",
		Documents:     docs,
		NewCheckpoint: newCheckpoint,
		ItemsTotal:    len(docs),
		ItemsSkipped:  skipped,
		HasMore:       len(list.Files) == maxDriveDocs,
	}
	// Deletions: the incremental query above never sees trashed or removed
	// files, so list every live file id in scope and let the knowledge layer
	// diff — only when the listing completed, once, on the batch that
	// finishes a backfill.
	if !res.HasMore {
		if ids, complete, err := p.listLiveIDs(ctx); err == nil && complete {
			res.ListingComplete, res.ListedIDs = true, ids
		}
	}
	return res, nil
}

type driveUser struct {
	EmailAddress string `json:"emailAddress"`
	DisplayName  string `json:"displayName"`
}

func (u driveUser) name() string {
	if u.DisplayName != "" {
		return u.DisplayName
	}
	return u.EmailAddress
}

// listLiveIDs lists the ids of every non-trashed file in scope. complete is
// false when the listing hit its cap.
func (p *GoogleDriveProvider) listLiveIDs(ctx context.Context) ([]string, bool, error) {
	q := []string{"trashed = false"}
	if p.folderID != "" {
		q = append(q, fmt.Sprintf("'%s' in parents", p.folderID))
	}
	var ids []string
	token := ""
	for page := 0; page < maxDriveListPages; page++ {
		params := url.Values{
			"q":                         {strings.Join(q, " and ")},
			"pageSize":                  {fmt.Sprint(driveListPageSize)},
			"fields":                    {"nextPageToken,files(id)"},
			"supportsAllDrives":         {"true"},
			"includeItemsFromAllDrives": {"true"},
		}
		if token != "" {
			params.Set("pageToken", token)
		}
		var list struct {
			NextPageToken string `json:"nextPageToken"`
			Files         []struct {
				ID string `json:"id"`
			} `json:"files"`
		}
		if err := p.getJSON(ctx, driveAPIBase+"/files?"+params.Encode(), &list); err != nil {
			return nil, false, err
		}
		for _, f := range list.Files {
			ids = append(ids, "gdrive-"+f.ID)
		}
		if list.NextPageToken == "" {
			return ids, true, nil
		}
		token = list.NextPageToken
	}
	return ids, false, nil
}

// fileText pulls readable text for supported mime types.
func (p *GoogleDriveProvider) fileText(ctx context.Context, id, mime string) (string, error) {
	switch {
	case mime == "application/vnd.google-apps.document",
		mime == "application/vnd.google-apps.presentation":
		return p.getText(ctx, fmt.Sprintf("%s/files/%s/export?mimeType=text%%2Fplain", driveAPIBase, id))
	case mime == "application/vnd.google-apps.spreadsheet":
		return p.getText(ctx, fmt.Sprintf("%s/files/%s/export?mimeType=text%%2Fcsv", driveAPIBase, id))
	case strings.HasPrefix(mime, "text/"):
		return p.getText(ctx, fmt.Sprintf("%s/files/%s?alt=media&supportsAllDrives=true", driveAPIBase, id))
	default:
		return "", fmt.Errorf("unsupported mime type %s", mime)
	}
}

func (p *GoogleDriveProvider) getJSON(ctx context.Context, u string, out interface{}) error {
	body, err := p.get(ctx, u)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

func (p *GoogleDriveProvider) getText(ctx context.Context, u string) (string, error) {
	body, err := p.get(ctx, u)
	return string(body), err
}

func (p *GoogleDriveProvider) get(ctx context.Context, u string) ([]byte, error) {
	tok, err := p.token(ctx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDriveByte))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, domain.NewHTTPError("google_drive API", resp, body)
	}
	return body, nil
}
