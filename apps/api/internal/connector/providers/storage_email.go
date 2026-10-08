package providers

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"company-brain/api/internal/connector/domain"
	"github.com/google/uuid"
)

// OneDriveProvider syncs a user's OneDrive files via Microsoft Graph's
// delta query — the checkpoint is an opaque Graph deltaLink, not a
// timestamp, the same pattern as TeamsProvider.SyncMessages.
//
// Credential payload: {"token": "...", "refresh_token": "..."} — written by
// the OAuth callback (internal/connector/interfaces.ConnectorHandler.Callback).
type OneDriveProvider struct {
	baseProvider
	graph *msGraphClient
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
		Implemented:      true,
	}
}

func (p *OneDriveProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:        true,
		SupportsPolling:      true,
		SupportsIncremental:  true,
		SupportsAttachments:  true,
		SupportsDeleteEvents: true,
		IngestKinds:          []string{"documents"},
		DeletionSync:         true,
	}
}

func (p *OneDriveProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *OneDriveProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	payload, err := parseMSOAuthCredential(cred, "onedrive")
	if err != nil {
		return err
	}
	p.graph = newMSGraphClient(payload.Token)
	return nil
}

func (p *OneDriveProvider) Validate(ctx context.Context) error {
	if p.graph == nil {
		return fmt.Errorf("onedrive: no token configured")
	}
	var me struct{ ID string }
	return p.graph.get(ctx, "/me/drive", &me)
}

func (p *OneDriveProvider) RefreshCredentials(ctx context.Context, cred *domain.ConnectorCredential) (*domain.ConnectorCredential, error) {
	return refreshMSCredential(ctx, cred)
}

type driveItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	File *struct {
		MimeType string `json:"mimeType"`
	} `json:"file"`
	Size                     int64        `json:"size"`
	WebURL                   string       `json:"webUrl"`
	CreatedDateTime          time.Time    `json:"createdDateTime"`
	LastModifiedDateTime     time.Time    `json:"lastModifiedDateTime"`
	LastModifiedBy           *graphActor  `json:"lastModifiedBy,omitempty"`
	CreatedBy                *graphActor  `json:"createdBy,omitempty"`
	Deleted                  *struct{}    `json:"deleted,omitempty"`
	Removed                  *graphRemove `json:"@removed,omitempty"`
	AdditionalDownloadURLKey string       `json:"@microsoft.graph.downloadUrl"`
}

// graphActor is Graph's identitySet (who created/modified an item).
type graphActor struct {
	User *struct {
		DisplayName string `json:"displayName"`
		Email       string `json:"email"`
	} `json:"user,omitempty"`
}

func (a *graphActor) name() string {
	if a == nil || a.User == nil {
		return ""
	}
	if a.User.DisplayName != "" {
		return a.User.DisplayName
	}
	return a.User.Email
}

// graphRemove is the @removed annotation a delta feed puts on an item that
// left the collection ({"reason": "deleted" | "changed"}).
type graphRemove struct {
	Reason string `json:"reason"`
}

// isDeleted reports whether a delta feed entry is a deletion: the driveItem
// "deleted" facet, or @removed with reason "deleted" (Graph's "changed"
// means moved out of scope or lost access — also gone from what syncs).
func (it driveItem) isDeleted() bool {
	return it.Deleted != nil || it.Removed != nil
}

// author is who last modified the item, else who created it.
func (it driveItem) author() string {
	if n := it.LastModifiedBy.name(); n != "" {
		return n
	}
	return it.CreatedBy.name()
}

// driveDocument maps a downloaded drive item to a canonical document.
func driveDocument(prefix string, item driveItem, content []byte, meta map[string]string) *domain.CanonicalDocument {
	return &domain.CanonicalDocument{
		ExternalID:  prefix + item.ID,
		Title:       item.Name,
		Content:     string(content),
		ContentType: "text/plain",
		Size:        item.Size,
		SourceURL:   item.WebURL,
		Author:      item.author(),
		Tags:        []string{strings.TrimSuffix(prefix, "-")},
		Metadata:    meta,
		CreatedAt:   item.CreatedDateTime,
		UpdatedAt:   item.LastModifiedDateTime,
	}
}

// SyncDocuments walks the drive's delta feed and downloads text-like files
// (same skip-binary policy as Dropbox/Google Drive — a delta feed reports
// every file type, but only text-extractable ones become documents).
func (p *OneDriveProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	path := cp.CheckpointValue
	if path == "" {
		path = "/me/drive/root/delta"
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
			return nil, fmt.Errorf("onedrive: delta query: %w", err)
		}

		for _, item := range result.Value {
			if item.isDeleted() {
				deleted = append(deleted, "onedrive-"+item.ID) // tombstone
				continue
			}
			if item.File == nil {
				continue // folders carry no text content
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
			docs = append(docs, driveDocument("onedrive-", item, content, nil))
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

// ---- Dropbox ----

// DropboxProvider syncs Dropbox files and paper documents.
//
// Configuration keys:
//   - "folder_path": Dropbox path to sync, e.g. "/Team Docs" (optional,
//     defaults to the whole account root "")
//
// Credential payload (ConnectorCredential.EncryptedPayload, JSON):
//   - {"token": "<OAuth access token>", "refresh_token": "<optional>"}
type DropboxProvider struct {
	baseProvider
	token      string
	folderPath string
	client     *http.Client
}

func NewDropboxProvider() *DropboxProvider {
	return &DropboxProvider{client: &http.Client{Timeout: 60 * time.Second}}
}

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
		Implemented:      true,
	}
}

func (p *DropboxProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsIncremental: true,
		SupportsAttachments: true,
		IngestKinds:         []string{"documents"},
		DeletionSync:        true,
	}
}

func (p *DropboxProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if cfg != nil && cfg.Config != nil {
		if fp, ok := cfg.Config["folder_path"].(string); ok {
			p.folderPath = fp
		}
	}
	return nil
}

func (p *DropboxProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	if cred == nil || len(cred.EncryptedPayload) == 0 {
		return fmt.Errorf("dropbox: no credential configured")
	}
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(cred.EncryptedPayload, &payload); err != nil {
		return fmt.Errorf("dropbox: invalid credential payload: %w", err)
	}
	if payload.Token == "" {
		return fmt.Errorf("dropbox: credential payload has no token")
	}
	p.token = payload.Token
	return nil
}

func (p *DropboxProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("dropbox: no token configured")
	}
	var account struct {
		AccountID string `json:"account_id"`
	}
	if err := p.rpc(ctx, "https://api.dropboxapi.com/2/users/get_current_account", nil, &account); err != nil {
		return fmt.Errorf("dropbox: token validation failed: %w", err)
	}
	return nil
}

type dropboxEntry struct {
	Tag            string `json:".tag"`
	Name           string `json:"name"`
	PathLower      string `json:"path_lower"`
	ID             string `json:"id"`
	Size           int64  `json:"size"`
	ServerModified string `json:"server_modified"`
}

// textLikeExtensions is intentionally small: Dropbox stores mostly opaque
// binary files (PDFs, Office docs, images), and downloading+"reading" those
// as text would just inject binary noise into the knowledge base. Matches
// the same "skip what we can't turn into real text" policy as Google Drive.
var textLikeExtensions = []string{".txt", ".md", ".markdown", ".csv", ".json", ".yaml", ".yml", ".log"}

func isTextLikeName(name string) bool {
	lower := strings.ToLower(name)
	for _, ext := range textLikeExtensions {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

// SyncDocuments lists files under folderPath (recursively) and downloads
// text-like ones modified since the checkpoint. Dropbox's list_folder API
// has no server-side "modified since" filter, so filtering happens
// client-side against each entry's server_modified timestamp.
func (p *DropboxProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	var checkpointTime time.Time
	if cp.CheckpointValue != "" {
		checkpointTime, _ = time.Parse(time.RFC3339, cp.CheckpointValue)
	}

	var entries []dropboxEntry
	var result struct {
		Entries []dropboxEntry `json:"entries"`
		Cursor  string         `json:"cursor"`
		HasMore bool           `json:"has_more"`
	}
	if err := p.rpc(ctx, "https://api.dropboxapi.com/2/files/list_folder",
		map[string]interface{}{"path": p.folderPath, "recursive": true}, &result); err != nil {
		return nil, fmt.Errorf("dropbox: list_folder: %w", err)
	}
	entries = append(entries, result.Entries...)
	for result.HasMore {
		if err := p.rpc(ctx, "https://api.dropboxapi.com/2/files/list_folder/continue",
			map[string]interface{}{"cursor": result.Cursor}, &result); err != nil {
			return nil, fmt.Errorf("dropbox: list_folder/continue: %w", err)
		}
		entries = append(entries, result.Entries...)
	}

	newest := checkpointTime
	var docs []*domain.CanonicalDocument
	var listed []string
	var skipped int
	for _, e := range entries {
		if e.Tag != "file" {
			continue
		}
		listed = append(listed, "dropbox-"+e.ID)
		modified, _ := time.Parse(time.RFC3339, e.ServerModified)
		if !checkpointTime.IsZero() && !modified.After(checkpointTime) {
			continue
		}
		if modified.After(newest) {
			newest = modified
		}
		if !isTextLikeName(e.Name) {
			skipped++
			continue
		}
		content, err := p.download(ctx, e.PathLower)
		if err != nil {
			skipped++
			continue
		}
		docs = append(docs, &domain.CanonicalDocument{
			ExternalID:  "dropbox-" + e.ID,
			Title:       e.Name,
			Content:     string(content),
			ContentType: "text/plain",
			Size:        e.Size,
			SourceURL:   "https://www.dropbox.com/home" + e.PathLower,
			Tags:        []string{"dropbox"},
			Metadata:    map[string]string{"path": e.PathLower},
			UpdatedAt:   modified,
		})
	}
	// list_folder above walked the whole folder tree to the end (has_more
	// false), so it is a complete listing: files gone from it were deleted
	// (or moved out of the synced folder).

	newCheckpoint := cp.CheckpointValue
	if !newest.IsZero() {
		newCheckpoint = newest.UTC().Format(time.RFC3339)
	}
	return &domain.SyncResult{
		ObjectType:      "documents",
		Documents:       docs,
		NewCheckpoint:   newCheckpoint,
		ItemsTotal:      len(docs),
		ItemsSkipped:    skipped,
		ListingComplete: true,
		ListedIDs:       listed,
	}, nil
}

func (p *DropboxProvider) rpc(ctx context.Context, endpoint string, body interface{}, out interface{}) error {
	reqBody, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return fmt.Errorf("dropbox: rate limited (retry-after %s)", resp.Header.Get("Retry-After"))
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("dropbox: %s returned %d: %.200s", endpoint, resp.StatusCode, string(respBody))
	}
	return json.Unmarshal(respBody, out)
}

// download fetches raw file content via Dropbox's content-endpoint —
// distinct from the JSON RPC API, args go in a header, the body is the raw
// file bytes.
func (p *DropboxProvider) download(ctx context.Context, path string) ([]byte, error) {
	argJSON, err := json.Marshal(map[string]string{"path": path})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://content.dropboxapi.com/2/files/download", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Dropbox-API-Arg", string(argJSON))

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 5<<20)) // 5 MB cap for text files
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("dropbox: download %s returned %d: %.200s", path, resp.StatusCode, string(body))
	}
	return body, nil
}

// ---- Gmail ----

// GmailProvider syncs Gmail emails and attachments.
type GmailProvider struct {
	baseProvider
	token  string
	client *http.Client // set by UseProxy: Gmail syncs only over a Nango connection
	query  string       // config "query": which mail becomes knowledge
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
		IngestKinds:         []string{"messages"},
		DeletionSync:        true,
	}
}

func (p *GmailProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if cfg != nil && cfg.Config != nil {
		p.query, _ = cfg.Config["query"].(string)
	}
	return nil
}

func (p *GmailProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	return NotImplementedError("gmail")
}

func (p *GmailProvider) Validate(ctx context.Context) error {
	if p.client == nil {
		return NotImplementedError("gmail")
	}
	var profile struct {
		EmailAddress string `json:"emailAddress"`
	}
	return p.getJSON(ctx, gmailAPIBase+"/users/me/profile", &profile)
}

// SyncDocuments: mail syncs as messages (see gmail_sync.go).
func (p *GmailProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "documents", NewCheckpoint: cp.CheckpointValue}, nil
}

// SupportsAction reports whether Gmail provider can perform the named action.
func (p *GmailProvider) SupportsAction(action string) bool {
	return action == "email_send"
}

// ExecuteAction handles email write-back actions.
func (p *GmailProvider) ExecuteAction(ctx context.Context, workspaceID, actorID uuid.UUID, action string, payload json.RawMessage) (json.RawMessage, error) {
	if action != "email_send" {
		return nil, fmt.Errorf("gmail: unsupported action %q", action)
	}
	var pl struct {
		To      string   `json:"to"`
		Subject string   `json:"subject"`
		Body    string   `json:"body"`
		CC      []string `json:"cc,omitempty"`
	}
	if err := json.Unmarshal(payload, &pl); err != nil {
		return nil, fmt.Errorf("gmail: invalid payload: %w", err)
	}
	if pl.To == "" || pl.Subject == "" {
		return nil, fmt.Errorf("gmail: to and subject required")
	}

	if p.token == "" {
		// Never report success for something that did not happen.
		return nil, fmt.Errorf("Gmail %w", ErrActionNotConnected)
	}

	rawMsg := fmt.Sprintf("To: %s\r\nSubject: %s\r\nContent-Type: text/plain; charset=\"UTF-8\"\r\n\r\n%s", pl.To, pl.Subject, pl.Body)
	encoded := base64.URLEncoding.EncodeToString([]byte(rawMsg))
	bodyBytes, _ := json.Marshal(map[string]string{"raw": encoded})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://gmail.googleapis.com/gmail/v1/users/me/messages/send", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("gmail: api error status %d: %s", resp.StatusCode, string(respBytes))
	}
	return json.RawMessage(respBytes), nil
}

// ---- Outlook ----

// OutlookProvider syncs a user's Outlook inbox via Microsoft Graph's delta
// query — checkpoint semantics match OneDriveProvider/TeamsProvider (an
// opaque Graph deltaLink, not a timestamp).
//
// Credential payload: {"token": "...", "refresh_token": "..."} — written by
// the OAuth callback (internal/connector/interfaces.ConnectorHandler.Callback).
type OutlookProvider struct {
	baseProvider
	graph *msGraphClient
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
		Implemented:      true,
	}
}

func (p *OutlookProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsIncremental: true,
		SupportsWebhook:     true,
		IngestKinds:         []string{"messages"},
		DeletionSync:        true,
	}
}

func (p *OutlookProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *OutlookProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	payload, err := parseMSOAuthCredential(cred, "outlook")
	if err != nil {
		return err
	}
	p.graph = newMSGraphClient(payload.Token)
	return nil
}

func (p *OutlookProvider) Validate(ctx context.Context) error {
	if p.graph == nil {
		return fmt.Errorf("outlook: no token configured")
	}
	var me struct{ ID string }
	return p.graph.get(ctx, "/me", &me)
}

func (p *OutlookProvider) RefreshCredentials(ctx context.Context, cred *domain.ConnectorCredential) (*domain.ConnectorCredential, error) {
	return refreshMSCredential(ctx, cred)
}

func (p *OutlookProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return nil, NotImplementedError("outlook documents (use SyncMessages instead)")
}

type outlookMessage struct {
	ID      string `json:"id"`
	Subject string `json:"subject"`
	From    *struct {
		EmailAddress struct {
			Address string `json:"address"`
			Name    string `json:"name"`
		} `json:"emailAddress"`
	} `json:"from"`
	BodyPreview          string                   `json:"bodyPreview"`
	Body                 struct{ Content string } `json:"body"`
	ReceivedDateTime     time.Time                `json:"receivedDateTime"`
	LastModifiedDateTime time.Time                `json:"lastModifiedDateTime"`
	WebLink              string                   `json:"webLink"`
	Removed              *graphRemove             `json:"@removed,omitempty"`
}

// SyncMessages walks the inbox's delta feed. The first sync (no checkpoint)
// gets every message in the folder plus a deltaLink to resume from. Each
// email becomes its own item (subject, sender, link to Outlook on the web),
// so an edit or a deletion in the mailbox reaches that one item; messages
// the feed marks @removed (deleted, or moved out of the inbox) are reported
// as deleted.
func (p *OutlookProvider) SyncMessages(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	path := cp.CheckpointValue
	if path == "" {
		path = "/me/mailFolders/inbox/messages/delta"
	}

	var docs []*domain.CanonicalDocument
	var deleted []string
	nextLink := path
	deltaLink := cp.CheckpointValue
	const maxPages = 5

	for page := 0; page < maxPages && nextLink != ""; page++ {
		var result struct {
			Value    []outlookMessage `json:"value"`
			NextLink string           `json:"@odata.nextLink"`
			Delta    string           `json:"@odata.deltaLink"`
		}
		if err := p.graph.get(ctx, nextLink, &result); err != nil {
			return nil, fmt.Errorf("outlook: delta query: %w", err)
		}

		for _, m := range result.Value {
			if m.Removed != nil {
				deleted = append(deleted, "outlook-"+m.ID)
				continue
			}
			if d := m.document(); d != nil {
				docs = append(docs, d)
			}
		}

		if result.Delta != "" {
			deltaLink = result.Delta
		}
		nextLink = result.NextLink
	}

	return &domain.SyncResult{
		ObjectType:    "messages",
		Documents:     docs,
		NewCheckpoint: deltaLink,
		ItemsTotal:    len(docs),
		Deleted:       deleted,
	}, nil
}

// document maps one email to a canonical document (nil when it has no text).
func (m outlookMessage) document() *domain.CanonicalDocument {
	sender, senderName := "", ""
	if m.From != nil {
		sender, senderName = m.From.EmailAddress.Address, m.From.EmailAddress.Name
	}
	body := stripHTMLTags(m.Body.Content)
	if body == "" {
		body = m.BodyPreview
	}
	if strings.TrimSpace(body) == "" {
		return nil
	}
	subject := m.Subject
	if subject == "" {
		subject = "(no subject)"
	}
	from := sender
	if senderName != "" {
		from = fmt.Sprintf("%s <%s>", senderName, sender)
	}
	updated := m.LastModifiedDateTime
	if updated.IsZero() {
		updated = m.ReceivedDateTime
	}
	return &domain.CanonicalDocument{
		ExternalID:  "outlook-" + m.ID,
		Title:       subject,
		Content:     fmt.Sprintf("From: %s\nDate: %s\n\n%s", from, m.ReceivedDateTime.UTC().Format(time.RFC1123Z), body),
		ContentType: "text/plain",
		SourceURL:   m.WebLink,
		Author:      from,
		Tags:        []string{"outlook"},
		Metadata:    map[string]string{"subject": m.Subject},
		CreatedAt:   m.ReceivedDateTime,
		UpdatedAt:   updated,
	}
}

type OutlookCalendarEventItem struct {
	ID          string `json:"id"`
	Subject     string `json:"subject"`
	BodyPreview string `json:"bodyPreview"`
	Start       struct {
		DateTime string `json:"dateTime"`
		TimeZone string `json:"timeZone"`
	} `json:"start"`
	End struct {
		DateTime string `json:"dateTime"`
		TimeZone string `json:"timeZone"`
	} `json:"end"`
	Location struct {
		DisplayName string `json:"displayName"`
	} `json:"location"`
	OnlineMeeting struct {
		JoinURL string `json:"joinUrl"`
	} `json:"onlineMeeting"`
	Attendees []struct {
		EmailAddress struct {
			Address string `json:"address"`
			Name    string `json:"name"`
		} `json:"emailAddress"`
	} `json:"attendees"`
}

func (p *OutlookProvider) FetchCalendarEvents(ctx context.Context, start, end time.Time) ([]OutlookCalendarEventItem, error) {
	if p.graph == nil {
		return nil, fmt.Errorf("outlook: no graph client configured")
	}
	path := fmt.Sprintf("/me/calendarView?startDateTime=%s&endDateTime=%s&$top=50",
		url.QueryEscape(start.Format(time.RFC3339)),
		url.QueryEscape(end.Format(time.RFC3339)),
	)
	var result struct {
		Value []OutlookCalendarEventItem `json:"value"`
	}
	if err := p.graph.get(ctx, path, &result); err != nil {
		return nil, fmt.Errorf("outlook: calendarView query: %w", err)
	}
	return result.Value, nil
}
