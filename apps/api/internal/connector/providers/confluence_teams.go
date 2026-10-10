package providers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"company-brain/api/internal/connector/domain"
)

// ConfluenceProvider syncs Confluence spaces, pages, and blog posts.
//
// Configuration keys:
//   - "base_url": "https://your-domain.atlassian.net" (required)
//
// Credential payload (ConnectorCredential.EncryptedPayload, JSON):
//   - {"email": "you@company.com", "token": "<API token>"} — same Atlassian
//     Cloud Basic-auth scheme as Jira.
type ConfluenceProvider struct {
	baseProvider
	email   string
	token   string
	baseURL string
	client  *http.Client
	// users caches Atlassian account id → display name for one run.
	users map[string]string
}

func NewConfluenceProvider() *ConfluenceProvider {
	return &ConfluenceProvider{client: &http.Client{Timeout: 30 * time.Second}}
}

func (p *ConfluenceProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "confluence",
		DisplayName:      "Confluence",
		Version:          "1.0.0",
		APIVersion:       "v2",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Confluence spaces, pages, and technical documentation.",
		LogoURL:          "https://wac-cdn.atlassian.com/assets/img/favicons/atlassian/favicon.png",
		Scopes:           []string{"read:confluence-content.all", "read:confluence-space.summary"},
		SupportedObjects: []string{"documents"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 500, BurstSize: 10},
		Capabilities:     p.Capabilities(),
		Implemented:      true,
	}
}

func (p *ConfluenceProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPAT:         true,
		SupportsPolling:     true,
		SupportsIncremental: true,
		SupportsAttachments: true,
		IngestKinds:         []string{"documents"},
		DeletionSync:        true,
	}
}

func (p *ConfluenceProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if cfg == nil || cfg.Config == nil {
		return fmt.Errorf("confluence: missing configuration")
	}
	u, _ := cfg.Config["base_url"].(string)
	if u == "" {
		return fmt.Errorf(`confluence: config "base_url" is required`)
	}
	p.baseURL = u
	return nil
}

func (p *ConfluenceProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	if cred == nil || len(cred.EncryptedPayload) == 0 {
		return fmt.Errorf("confluence: no credential configured")
	}
	var payload struct {
		Email string `json:"email"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal(cred.EncryptedPayload, &payload); err != nil {
		return fmt.Errorf("confluence: invalid credential payload: %w", err)
	}
	if payload.Email == "" || payload.Token == "" {
		return fmt.Errorf("confluence: credential payload requires both email and token")
	}
	p.email = payload.Email
	p.token = payload.Token
	return nil
}

func (p *ConfluenceProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("confluence: no token configured")
	}
	var spaces struct {
		Results []struct{ ID string } `json:"results"`
	}
	if err := p.get(ctx, "/wiki/api/v2/spaces?limit=1", &spaces); err != nil {
		return fmt.Errorf("confluence: token validation failed: %w", err)
	}
	return nil
}

type confluencePagesResult struct {
	Results []confluencePage `json:"results"`
	Links   struct {
		Next string `json:"next"`
		// Base is the wiki's browsable root ("https://acme.atlassian.net/wiki");
		// page webui links are relative to it.
		Base string `json:"base"`
	} `json:"_links"`
}

type confluencePage struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	SpaceID string `json:"spaceId"`
	Status  string `json:"status"`
	Body    struct {
		Storage struct {
			Value string `json:"value"`
		} `json:"storage"`
	} `json:"body"`
	Version struct {
		Number    int       `json:"number"`
		CreatedAt time.Time `json:"createdAt"`
		AuthorID  string    `json:"authorId"`
	} `json:"version"`
	AuthorID  string    `json:"authorId"`
	CreatedAt time.Time `json:"createdAt"`
	Links     struct {
		WebUI string `json:"webui"`
	} `json:"_links"`
}

var htmlTagPattern = regexp.MustCompile(`<[^>]*>`)

// storageToPlainText strips a Confluence storage-format (XHTML) body down
// to plain text. A full XHTML parse isn't worth it here — the ingestion
// pipeline re-derives structure from plain text for every other connector
// too, so this only needs to preserve reading order and word boundaries.
func storageToPlainText(storage string) string {
	text := htmlTagPattern.ReplaceAllString(storage, " ")
	text = strings.ReplaceAll(text, "&nbsp;", " ")
	text = strings.ReplaceAll(text, "&amp;", "&")
	text = strings.ReplaceAll(text, "&lt;", "<")
	text = strings.ReplaceAll(text, "&gt;", ">")
	return strings.Join(strings.Fields(text), " ")
}

// SyncDocuments pulls pages updated since the checkpoint (an RFC3339
// timestamp), across every space the credential can see.
func (p *ConfluenceProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	if lc, ok := parseListCursor(cp.CheckpointValue); ok {
		return p.continuePageListing(ctx, lc)
	}
	cur := parsePaged(cp.CheckpointValue)
	var checkpointTime time.Time
	if cur.Since != "" {
		checkpointTime, _ = time.Parse(time.RFC3339, cur.Since)
	}

	q := url.Values{
		"limit":       {"50"},
		"body-format": {"storage"},
		"sort":        {"-modified-date"},
	}
	path := "/wiki/api/v2/pages?" + q.Encode()
	if cur.Page != "" {
		path = cur.Page // resume where a previous batch left off
	}

	var docs []*domain.CanonicalDocument
	newest := checkpointTime
	if t, err := time.Parse(time.RFC3339, cur.newestOf()); err == nil && t.After(newest) {
		newest = t
	}
	const maxPages = 10 // 10 * 50 = 500 pages per batch; more batches while HasMore

	for i := 0; i < maxPages && path != ""; i++ {
		var result confluencePagesResult
		if err := p.get(ctx, path, &result); err != nil {
			return nil, fmt.Errorf("confluence: fetch pages: %w", err)
		}

		reachedCheckpoint := false
		for _, pg := range result.Results {
			modified := pg.Version.CreatedAt
			if !checkpointTime.IsZero() && !modified.After(checkpointTime) {
				reachedCheckpoint = true
				break
			}
			if modified.After(newest) {
				newest = modified
			}
			content := storageToPlainText(pg.Body.Storage.Value)
			author := pg.Version.AuthorID
			if author == "" {
				author = pg.AuthorID
			}
			docs = append(docs, &domain.CanonicalDocument{
				ExternalID:  "confluence-" + pg.ID,
				Title:       pg.Title,
				Content:     content,
				ContentType: "text/plain",
				Size:        int64(len(content)),
				SourceURL:   p.pageURL(result.Links.Base, pg.Links.WebUI),
				Author:      p.userName(ctx, author),
				Tags:        []string{"confluence"},
				Metadata:    map[string]string{"space_id": pg.SpaceID, "page_id": pg.ID},
				CreatedAt:   pg.CreatedAt,
				UpdatedAt:   modified,
			})
		}

		if reachedCheckpoint || result.Links.Next == "" {
			path = ""
			break
		}
		path = result.Links.Next
	}

	newestValue := cur.Since
	if !newest.IsZero() {
		newestValue = newest.UTC().Format(time.RFC3339)
	}
	newCheckpoint, hasMore := cur.next(path, newestValue)
	res := &domain.SyncResult{
		ObjectType:    "documents",
		Documents:     docs,
		NewCheckpoint: newCheckpoint,
		HasMore:       hasMore,
		ItemsTotal:    len(docs),
	}
	// Trashed/deleted pages drop out of the (status=current) page list, so
	// a complete listing of page ids lets the knowledge layer trash them —
	// once, on the batch that finishes the listing. A space with more pages
	// than one batch can enumerate carries the half-finished listing into the
	// next batch rather than discarding every id it had gathered, which is
	// how reconciliation used to be lost for exactly the large spaces that
	// need it.
	if !hasMore {
		ids, next, err := p.listPageIDs(ctx, "", nil)
		switch {
		case err != nil:
			// Never reconcile on a partial listing; make the gap visible.
			res.ListingTruncated = true
		case next == "":
			res.ListingComplete, res.ListedIDs = true, ids
		default:
			res.HasMore = true
			res.NewCheckpoint = encodeListCursor(listCursor{Base: newCheckpoint, Next: next, IDs: ids})
		}
	}
	return res, nil
}

// continuePageListing resumes a page-id listing whose pages outran a single
// batch. Content is skipped while it runs; Base restores the content
// checkpoint when the listing finishes.
func (p *ConfluenceProvider) continuePageListing(ctx context.Context, lc *listCursor) (*domain.SyncResult, error) {
	ids, next, err := p.listPageIDs(ctx, lc.Next, lc.IDs)
	if err != nil {
		return nil, fmt.Errorf("confluence: list pages: %w", err)
	}
	return listingBatch("documents", lc.Base, next, ids), nil
}

// maxConfluenceListPages caps one batch of the deletion listing (250 ids per
// page).
const maxConfluenceListPages = 40

// listPageIDs appends up to maxConfluenceListPages pages of current page ids
// to ids, starting at path ("" means the first page), and returns where to
// continue — "" when the listing is exhausted.
func (p *ConfluenceProvider) listPageIDs(ctx context.Context, path string, ids []string) ([]string, string, error) {
	if path == "" {
		path = "/wiki/api/v2/pages?" + url.Values{"limit": {"250"}, "status": {"current"}}.Encode()
	}
	for i := 0; i < maxConfluenceListPages; i++ {
		var result confluencePagesResult
		if err := p.get(ctx, path, &result); err != nil {
			return nil, "", err
		}
		for _, pg := range result.Results {
			ids = append(ids, "confluence-"+pg.ID)
		}
		if result.Links.Next == "" {
			return ids, "", nil
		}
		path = result.Links.Next
	}
	return ids, path, nil
}

// pageURL is a page's browsable link: webui is relative to the wiki root.
func (p *ConfluenceProvider) pageURL(base, webui string) string {
	if webui == "" {
		return ""
	}
	if base == "" {
		base = strings.TrimRight(p.baseURL, "/") + "/wiki"
	}
	return strings.TrimRight(base, "/") + webui
}

// userName resolves an Atlassian account id to a display name (cached;
// falls back to the id).
func (p *ConfluenceProvider) userName(ctx context.Context, accountID string) string {
	if accountID == "" {
		return ""
	}
	if p.users == nil {
		p.users = map[string]string{}
	}
	if n, ok := p.users[accountID]; ok {
		return n
	}
	name := accountID
	var u struct {
		DisplayName string `json:"displayName"`
	}
	if err := p.get(ctx, "/wiki/rest/api/user?"+url.Values{"accountId": {accountID}}.Encode(), &u); err == nil && u.DisplayName != "" {
		name = u.DisplayName
	}
	p.users[accountID] = name
	return name
}

// ─── HTTP helpers ─────────────────────────────────────────────────────────────

func (p *ConfluenceProvider) get(ctx context.Context, path string, out interface{}) error {
	full := path
	if !strings.HasPrefix(path, "http") {
		full = p.baseURL + path
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, full, nil)
	if err != nil {
		return err
	}
	basic := base64.StdEncoding.EncodeToString([]byte(p.email + ":" + p.token))
	req.Header.Set("Authorization", "Basic "+basic)
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return domain.NewHTTPError("confluence "+path, resp, body)
	}
	return json.Unmarshal(body, out)
}

// ---- Microsoft Teams ----

// TeamsProvider integrates Microsoft Teams channel messages via the
// Microsoft Graph delta query API — the only mechanism Graph offers for
// incremental message sync (there's no server-side "since" filter on the
// plain messages endpoint).
//
// Configuration keys:
//   - "team_id": the Microsoft 365 group / Team to sync (required)
//   - "channel_id": the channel within that team to sync (required)
//
// Credential payload: {"token": "...", "refresh_token": "..."} — written by
// the OAuth callback (internal/connector/interfaces.ConnectorHandler.Callback).
type TeamsProvider struct {
	baseProvider
	teamID    string
	channelID string
	graph     *msGraphClient
}

func NewTeamsProvider() *TeamsProvider { return &TeamsProvider{} }

func (p *TeamsProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "microsoft_teams",
		DisplayName:      "Microsoft Teams",
		Version:          "1.0.0",
		APIVersion:       "v1.0",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Microsoft Teams channels, messages, and meeting notes.",
		LogoURL:          "https://upload.wikimedia.org/wikipedia/commons/thumb/c/c9/Microsoft_Office_Teams_%282018%E2%80%93present%29.svg/120px-Microsoft_Office_Teams_%282018%E2%80%93present%29.svg.png",
		Scopes:           []string{"ChannelMessage.Read.All", "Channel.ReadBasic.All", "Files.Read.All"},
		SupportedObjects: []string{"messages", "channels", "attachments"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 600, BurstSize: 10},
		Capabilities:     p.Capabilities(),
		Implemented:      true,
	}
}

func (p *TeamsProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsWebhook:     true,
		SupportsIncremental: true,
		SupportsAttachments: true,
		SupportsChannels:    true,
		SupportsUsers:       true,
		IngestKinds:         []string{"messages"},
	}
}

// Initialize deliberately does not require team_id/channel_id: a connector
// created through the OAuth flow reaches Connected with a valid token but
// no config yet (see GitHubProvider.Initialize for the same reasoning).
// SyncMessages/SyncChannels enforce it once a sync is actually attempted.
func (p *TeamsProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if cfg == nil || cfg.Config == nil {
		return nil
	}
	if teamID, ok := cfg.Config["team_id"].(string); ok {
		p.teamID = teamID
	}
	if channelID, ok := cfg.Config["channel_id"].(string); ok {
		p.channelID = channelID
	}
	return nil
}

func (p *TeamsProvider) requireTeamAndChannel() error {
	if p.teamID == "" || p.channelID == "" {
		return fmt.Errorf(`microsoft_teams: no team/channel configured yet — set them via PUT /connectors/{id}/config with {"config":{"team_id":"...","channel_id":"..."}}`)
	}
	return nil
}

func (p *TeamsProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	payload, err := parseMSOAuthCredential(cred, "microsoft_teams")
	if err != nil {
		return err
	}
	p.graph = newMSGraphClient(payload.Token)
	return nil
}

func (p *TeamsProvider) Validate(ctx context.Context) error {
	if p.graph == nil {
		return fmt.Errorf("microsoft_teams: no token configured")
	}
	var me struct{ ID string }
	return p.graph.get(ctx, "/me", &me)
}

func (p *TeamsProvider) RefreshCredentials(ctx context.Context, cred *domain.ConnectorCredential) (*domain.ConnectorCredential, error) {
	return refreshMSCredential(ctx, cred)
}

func (p *TeamsProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return nil, NotImplementedError("microsoft_teams documents (use SyncMessages/SyncChannels instead)")
}

type teamsChannelMessage struct {
	ID   string `json:"id"`
	From struct {
		User *struct {
			ID          string `json:"id"`
			DisplayName string `json:"displayName"`
		} `json:"user"`
	} `json:"from"`
	Body struct {
		Content     string `json:"content"`
		ContentType string `json:"contentType"`
	} `json:"body"`
	CreatedDateTime      time.Time `json:"createdDateTime"`
	LastModifiedDateTime time.Time `json:"lastModifiedDateTime"`
	DeletedDateTime      *string   `json:"deletedDateTime"`
}

// SyncMessages uses the delta query: the checkpoint is an opaque Graph
// deltaLink (not a timestamp) — the first sync passes no checkpoint and
// gets every message plus a deltaLink to resume from next time.
func (p *TeamsProvider) SyncMessages(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	if err := p.requireTeamAndChannel(); err != nil {
		return nil, err
	}
	path := cp.CheckpointValue
	if path == "" {
		path = fmt.Sprintf("/teams/%s/channels/%s/messages/delta", p.teamID, p.channelID)
	}

	var messages []*domain.CanonicalMessage
	var deleted []string
	nextLink := path
	deltaLink := cp.CheckpointValue
	const maxPages = 10 // per batch; more batches while HasMore

	for page := 0; page < maxPages && nextLink != ""; page++ {
		var result struct {
			Value    []teamsChannelMessage `json:"value"`
			NextLink string                `json:"@odata.nextLink"`
			Delta    string                `json:"@odata.deltaLink"`
		}
		if err := p.graph.get(ctx, nextLink, &result); err != nil {
			return nil, fmt.Errorf("microsoft_teams: fetch messages: %w", err)
		}

		for _, m := range result.Value {
			if m.DeletedDateTime != nil {
				// The delta feed reports a deletion as the item itself with
				// deletedDateTime set — that is the only notice of it we get,
				// since a later delta simply stops mentioning the message. Drop
				// it silently and the text it contributed stays in knowledge.
				deleted = append(deleted, teamsExternalID(m.ID))
				continue
			}
			authorID, authorName := "", ""
			if m.From.User != nil {
				authorID, authorName = m.From.User.ID, m.From.User.DisplayName
			}
			messages = append(messages, &domain.CanonicalMessage{
				ExternalID: teamsExternalID(m.ID),
				ChannelID:  p.channelID,
				AuthorID:   authorID,
				AuthorName: authorName,
				Content:    stripHTMLTags(m.Body.Content),
				Metadata:   map[string]string{"team_id": p.teamID},
				Timestamp:  m.LastModifiedDateTime,
			})
		}

		if result.Delta != "" {
			deltaLink = result.Delta
		}
		nextLink = result.NextLink
	}

	// Pages left: resume from the nextLink (Graph's paging links are
	// resumable) instead of restarting from the old deltaLink, which would
	// re-read the same pages forever.
	checkpoint, hasMore := deltaLink, false
	if nextLink != "" {
		checkpoint, hasMore = nextLink, true
	}
	return &domain.SyncResult{
		ObjectType:    "messages",
		Messages:      messages,
		Deleted:       deleted,
		NewCheckpoint: checkpoint,
		HasMore:       hasMore,
		ItemsTotal:    len(messages),
	}, nil
}

// teamsExternalID is a channel message's stable id in knowledge: the id the
// deletion feed names, so a deleted message maps back to the item it made.
func teamsExternalID(id string) string { return "teams-" + id }

func stripHTMLTags(s string) string {
	return storageToPlainText(s) // same "good enough" HTML stripper as Confluence
}

type teamsChannel struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Description string `json:"description"`
}

// SyncChannels discovers the channels within the configured team — a
// metadata/health signal (matching SlackProvider's SyncChannels), not
// ingested content; channel messages are what SyncMessages pulls.
func (p *TeamsProvider) SyncChannels(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	if p.teamID == "" {
		return nil, fmt.Errorf(`microsoft_teams: no team configured yet — set one via PUT /connectors/{id}/config with {"config":{"team_id":"..."}}`)
	}
	var result struct {
		Value []teamsChannel `json:"value"`
	}
	if err := p.graph.get(ctx, fmt.Sprintf("/teams/%s/channels", p.teamID), &result); err != nil {
		return nil, fmt.Errorf("microsoft_teams: fetch channels: %w", err)
	}
	return &domain.SyncResult{
		ObjectType:    "channels",
		NewCheckpoint: cp.CheckpointValue,
		ItemsTotal:    len(result.Value),
	}, nil
}
