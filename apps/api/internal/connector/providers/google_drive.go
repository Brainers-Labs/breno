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

	// Full listing for delete propagation: ids only, 1,000 per call, up to
	// maxDriveListPages pages per batch. A drive with more files than that
	// continues the listing in the next batch (a listCursor in the
	// checkpoint) rather than abandoning it — an abandoned listing silently
	// disabled reconciliation for exactly the largest drives.
	driveListPageSize = 1000
	maxDriveListPages = 25

	// Checkpoint namespacing. A Drive checkpoint is opaque; on the
	// incremental path it is a Drive Changes API page token. Prefixing it
	// keeps a legacy timestamp-style checkpoint (the RFC3339 value an earlier
	// version wrote) unambiguously distinct: anything that is neither empty
	// nor prefixed degrades to a full first sync rather than being fed to a
	// time comparison or to changes.list.
	//
	//   ""                          no checkpoint: first sync (full backfill)
	//   "gp:<changes page token>"   Drive Changes API cursor (incremental)
	//   "bk:<json>"                 first-sync walk in progress (resumable)
	driveCheckpointTokenPrefix    = "gp:"
	driveCheckpointBackfillPrefix = "bk:"

	// changes.list: page size 1,000 is the documented maximum; drain up to
	// this many pages per sync call before handing back for another batch.
	driveChangePageSize = 1000
	maxDriveChangePages = 20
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

// SyncDocuments syncs Google Drive incrementally.
//
// Two checkpoint shapes drive it (see the checkpoint constants):
//
//   - No usable checkpoint (empty, or a legacy timestamp an earlier version
//     wrote) — first sync: page through files.list to enumerate the drive and
//     pull its content, then hand over to the Drive Changes API by storing the
//     account's current startPageToken.
//   - A `gp:` page token — incremental: page through changes.list, which
//     reports edits AND removals, resuming exactly where the last page ended.
//     The page token IS the total order, so a page boundary cannot drop a file
//     — the bug the old `modifiedTime > '<checkpoint>'` query had (every file
//     whose modifiedTime fell in the checkpoint's second was excluded forever).
//
// Docs checked 2026-10-09:
//   - Query terms and operators
//     (https://developers.google.com/drive/api/guides/ref-search-terms): `id`
//     is not a documented query term at all, so `id > '…'` — and therefore a
//     composite `modifiedTime = '…' and id > '…'` tie-break — is NOT valid
//     syntax. `modifiedTime` accepts <=, <, =, !=, >, >= only.
//   - changes.list
//     (https://developers.google.com/drive/api/reference/rest/v3/changes/list):
//     parameters pageToken, pageSize (default 100, max 1,000), includeRemoved,
//     restrictToMyDrive, supportsAllDrives, includeItemsFromAllDrives, driveId;
//     response has changes[], nextPageToken (absent at the end, never expires)
//     and newStartPageToken (present only at the end of the list).
//   - changes.getStartPageToken
//     (https://developers.google.com/drive/api/reference/rest/v3/changes/getStartPageToken):
//     returns startPageToken, which never expires.
//   - Change fields
//     (https://developers.google.com/drive/api/reference/rest/v3/changes):
//     changeType ("file"|"drive"), time, removed, fileId, and file (the
//     updated File, present while it stays on the change list). Entries are in
//     chronological order.
func (p *GoogleDriveProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	if lc, ok := parseListCursor(cp.CheckpointValue); ok {
		return p.continueListing(ctx, lc)
	}
	changesToken, backfill := parseDriveCheckpoint(cp.CheckpointValue)
	if changesToken != "" {
		return p.syncChanges(ctx, changesToken)
	}
	return p.syncBackfill(ctx, backfill)
}

// driveBackfillCursor is the in-progress state of a first sync: the files.list
// page to resume from, plus the changes startPageToken captured before the walk
// began (so edits made while the multi-batch walk runs are still picked up by
// the changes feed afterwards rather than being missed).
type driveBackfillCursor struct {
	Start string `json:"start"`
	Page  string `json:"page"`
}

// parseDriveCheckpoint decodes a stored checkpoint into either a changes page
// token (incremental) or a backfill cursor (first sync). Any value it cannot
// confidently read — including a legacy RFC3339 timestamp — yields a fresh
// backfill, never an error and never a time comparison.
func parseDriveCheckpoint(cp string) (changesToken string, backfill *driveBackfillCursor) {
	switch {
	case cp == "":
		return "", nil
	case strings.HasPrefix(cp, driveCheckpointTokenPrefix):
		return strings.TrimPrefix(cp, driveCheckpointTokenPrefix), nil
	case strings.HasPrefix(cp, driveCheckpointBackfillPrefix):
		var c driveBackfillCursor
		if err := json.Unmarshal([]byte(strings.TrimPrefix(cp, driveCheckpointBackfillPrefix)), &c); err == nil && c.Start != "" {
			return "", &c
		}
	}
	return "", nil
}

func encodeDriveBackfillCursor(c driveBackfillCursor) string {
	b, _ := json.Marshal(c)
	return driveCheckpointBackfillPrefix + string(b)
}

// driveFile is the subset of a Drive File the sync reads.
type driveFile struct {
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	MimeType     string      `json:"mimeType"`
	Trashed      bool        `json:"trashed"`
	CreatedTime  time.Time   `json:"createdTime"`
	ModifiedTime time.Time   `json:"modifiedTime"`
	WebViewLink  string      `json:"webViewLink"`
	Parents      []string    `json:"parents"`
	Owners       []driveUser `json:"owners"`
}

// inFolder reports whether the file sits directly in folderID. Used to keep
// the changes feed (which is account-wide) inside a folder-scoped sync.
func (f driveFile) inFolder(folderID string) bool {
	for _, p := range f.Parents {
		if p == folderID {
			return true
		}
	}
	return false
}

// googleDriveDocument maps a Drive file plus its exported text to a canonical doc.
func googleDriveDocument(f driveFile, content string) *domain.CanonicalDocument {
	author := ""
	if len(f.Owners) > 0 {
		author = f.Owners[0].name()
	}
	return &domain.CanonicalDocument{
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
	}
}

// syncBackfill is the first sync. It walks files.list page by page — the page
// token, not a timestamp, is the cursor, so nothing is skipped at a page
// boundary — pulls text content, and on the final page switches to the changes
// feed by storing the account's current startPageToken. The walk is resumable
// across the engine's backfill batches.
func (p *GoogleDriveProvider) syncBackfill(ctx context.Context, cursor *driveBackfillCursor) (*domain.SyncResult, error) {
	var start, page string
	if cursor != nil {
		start, page = cursor.Start, cursor.Page
	}
	if start == "" {
		// Capture the changes cursor BEFORE enumerating: anything edited or
		// removed while this (possibly multi-batch) walk runs is then reported
		// by the changes feed rather than silently missed.
		tok, err := p.getStartPageToken(ctx)
		if err != nil {
			return nil, err
		}
		start = tok
	}

	q := []string{"trashed = false"}
	if p.folderID != "" {
		q = append(q, fmt.Sprintf("'%s' in parents", p.folderID))
	}
	params := url.Values{
		"q":                         {strings.Join(q, " and ")},
		"pageSize":                  {fmt.Sprint(maxDriveDocs)},
		"fields":                    {"nextPageToken,files(id,name,mimeType,trashed,createdTime,modifiedTime,webViewLink,parents,owners(emailAddress,displayName))"},
		"supportsAllDrives":         {"true"},
		"includeItemsFromAllDrives": {"true"},
	}
	if page != "" {
		params.Set("pageToken", page)
	}
	var list struct {
		NextPageToken string      `json:"nextPageToken"`
		Files         []driveFile `json:"files"`
	}
	if err := p.getJSON(ctx, driveAPIBase+"/files?"+params.Encode(), &list); err != nil {
		return nil, fmt.Errorf("google_drive: files.list: %w", err)
	}

	var docs []*domain.CanonicalDocument
	var skipped int
	for _, f := range list.Files {
		content, err := p.fileText(ctx, f.ID, f.MimeType)
		if err != nil || strings.TrimSpace(content) == "" {
			skipped++
			continue
		}
		docs = append(docs, googleDriveDocument(f, content))
	}

	res := &domain.SyncResult{
		ObjectType:   "documents",
		Documents:    docs,
		ItemsTotal:   len(docs),
		ItemsSkipped: skipped,
	}
	if list.NextPageToken != "" {
		// More pages to walk: resume this first sync in the next batch,
		// exactly where this page ended.
		res.HasMore = true
		res.NewCheckpoint = encodeDriveBackfillCursor(driveBackfillCursor{Start: start, Page: list.NextPageToken})
		return res, nil
	}

	// The walk reached the end. Content is fully enumerated, so every later
	// sync is incremental from the captured startPageToken. The deletion
	// reconciliation listing is separate (it must include files whose text we
	// could not read) and may not fit one batch: start it here and carry it
	// across batches via a listCursor until every page is in, then reconcile
	// the files deleted before the changes cursor existed from that listing.
	base := driveCheckpointTokenPrefix + start
	res.NewCheckpoint = base
	ids, next, err := p.listLiveIDs(ctx, "", nil)
	if err != nil {
		// A failed listing must never be read as "everything else is
		// deleted": skip reconciliation, but say so.
		res.ListingTruncated = true
		return res, nil
	}
	if next == "" {
		res.ListingComplete, res.ListedIDs = true, ids
		return res, nil
	}
	res.HasMore = true
	res.NewCheckpoint = encodeListCursor(listCursor{Base: base, Next: next, IDs: ids})
	return res, nil
}

// continueListing finishes a reconciliation listing whose pages outran a
// single batch of the first sync. No content runs here — the backfill already
// enumerated it — so this only keeps gathering ids until the listing ends,
// then restores the changes checkpoint the listing began from.
func (p *GoogleDriveProvider) continueListing(ctx context.Context, lc *listCursor) (*domain.SyncResult, error) {
	ids, next, err := p.listLiveIDs(ctx, lc.Next, lc.IDs)
	if err != nil {
		return nil, fmt.Errorf("google_drive: files.list: %w", err)
	}
	return listingBatch("documents", lc.Base, next, ids), nil
}

// syncChanges walks the Drive Changes API from a saved page token. Each page is
// applied in chronological order and the token the feed hands back becomes the
// checkpoint, so a page boundary resumes exactly where the previous page ended.
// Removals (removed=true, or a trashed file) become tombstones. A change feed
// is not a complete listing, so ListingComplete is never claimed here.
func (p *GoogleDriveProvider) syncChanges(ctx context.Context, token string) (*domain.SyncResult, error) {
	params := url.Values{
		"pageToken":                 {token},
		"pageSize":                  {fmt.Sprint(driveChangePageSize)},
		"includeRemoved":            {"true"},
		"restrictToMyDrive":         {"false"},
		"supportsAllDrives":         {"true"},
		"includeItemsFromAllDrives": {"true"},
		"fields":                    {"nextPageToken,newStartPageToken,changes(fileId,removed,file(id,name,mimeType,trashed,createdTime,modifiedTime,webViewLink,parents,owners(emailAddress,displayName)))"},
	}
	var docs []*domain.CanonicalDocument
	var deleted []string
	var skipped int
	next, newStart := token, ""
	for page := 0; page < maxDriveChangePages && next != ""; page++ {
		params.Set("pageToken", next)
		var resp struct {
			NextPageToken     string `json:"nextPageToken"`
			NewStartPageToken string `json:"newStartPageToken"`
			Changes           []struct {
				FileID  string     `json:"fileId"`
				Removed bool       `json:"removed"`
				File    *driveFile `json:"file"`
			} `json:"changes"`
		}
		if err := p.getJSON(ctx, driveAPIBase+"/changes?"+params.Encode(), &resp); err != nil {
			return nil, fmt.Errorf("google_drive: changes.list: %w", err)
		}
		for _, ch := range resp.Changes {
			switch {
			case ch.Removed || ch.File == nil || ch.File.Trashed:
				// Deleted, trashed, or access lost: report a tombstone.
				if ch.FileID != "" {
					deleted = append(deleted, "gdrive-"+ch.FileID)
				}
			case p.folderID != "" && !ch.File.inFolder(p.folderID):
				continue // the changes feed is account-wide; stay in scope
			default:
				content, err := p.fileText(ctx, ch.File.ID, ch.File.MimeType)
				if err != nil || strings.TrimSpace(content) == "" {
					skipped++
					continue
				}
				docs = append(docs, googleDriveDocument(*ch.File, content))
			}
		}
		if resp.NewStartPageToken != "" {
			newStart = resp.NewStartPageToken
		}
		next = resp.NextPageToken
	}

	res := &domain.SyncResult{
		ObjectType:   "documents",
		Documents:    docs,
		Deleted:      deleted,
		ItemsTotal:   len(docs),
		ItemsSkipped: skipped,
	}
	switch {
	case next != "":
		// Stopped mid-feed: the next page token resumes exactly here.
		res.HasMore = true
		res.NewCheckpoint = driveCheckpointTokenPrefix + next
	case newStart != "":
		// Drained to the end: newStartPageToken is the cursor for next time.
		res.NewCheckpoint = driveCheckpointTokenPrefix + newStart
	default:
		res.NewCheckpoint = driveCheckpointTokenPrefix + token
	}
	return res, nil
}

// getStartPageToken returns the account's current Drive changes page token (it
// never expires) — the cursor every later incremental sync advances from.
func (p *GoogleDriveProvider) getStartPageToken(ctx context.Context) (string, error) {
	var out struct {
		StartPageToken string `json:"startPageToken"`
	}
	if err := p.getJSON(ctx, driveAPIBase+"/changes/startPageToken?supportsAllDrives=true", &out); err != nil {
		return "", fmt.Errorf("google_drive: changes.getStartPageToken: %w", err)
	}
	if out.StartPageToken == "" {
		return "", fmt.Errorf("google_drive: changes.getStartPageToken returned no token")
	}
	return out.StartPageToken, nil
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

// listLiveIDs appends up to maxDriveListPages pages of ids of non-trashed
// files in scope to ids, starting from the page token start ("" = first
// page). An empty next return means the listing is complete; a non-empty one
// is the page token the next batch resumes from, so a listing larger than one
// batch is finished over several batches instead of being dropped.
func (p *GoogleDriveProvider) listLiveIDs(ctx context.Context, start string, ids []string) ([]string, string, error) {
	q := []string{"trashed = false"}
	if p.folderID != "" {
		q = append(q, fmt.Sprintf("'%s' in parents", p.folderID))
	}
	token := start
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
			return nil, "", err
		}
		for _, f := range list.Files {
			ids = append(ids, "gdrive-"+f.ID)
		}
		if list.NextPageToken == "" {
			return ids, "", nil
		}
		token = list.NextPageToken
	}
	return ids, token, nil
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
