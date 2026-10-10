package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"company-brain/api/internal/connector/domain"
)

// NotionProvider integrates with Notion's API to sync pages and databases.
//
// Credential payload (ConnectorCredential.EncryptedPayload, JSON):
//   - {"token": "<internal integration token or OAuth access token>"}
type NotionProvider struct {
	baseProvider
	token   string
	apiBase string
	client  *http.Client
	// users caches user id → name for one provider instance (a sync run).
	users map[string]string
}

func NewNotionProvider() *NotionProvider {
	return &NotionProvider{
		apiBase: "https://api.notion.com/v1",
		client:  &http.Client{Timeout: 30 * time.Second},
	}
}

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
		Implemented:      true,
	}
}

func (p *NotionProvider) Capabilities() domain.ConnectorCapabilities {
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

func (p *NotionProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

// Authenticate reads the token from the credential payload: {"token": "..."}.
// Notion accepts both internal-integration tokens (secret_...) and OAuth
// access tokens (ntn_...) the same way — a plain Bearer header.
func (p *NotionProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	if cred == nil || len(cred.EncryptedPayload) == 0 {
		return fmt.Errorf("notion: no credential configured")
	}
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(cred.EncryptedPayload, &payload); err != nil {
		return fmt.Errorf("notion: invalid credential payload: %w", err)
	}
	if payload.Token == "" {
		return fmt.Errorf("notion: credential payload has no token")
	}
	p.token = payload.Token
	return nil
}

func (p *NotionProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("notion: no token configured")
	}
	var me struct {
		ID string `json:"id"`
	}
	if err := p.get(ctx, "/users/me", &me); err != nil {
		return fmt.Errorf("notion: token validation failed: %w", err)
	}
	return nil
}

type notionSearchResult struct {
	Results    []notionPage `json:"results"`
	HasMore    bool         `json:"has_more"`
	NextCursor *string      `json:"next_cursor"`
}

type notionPage struct {
	ID             string                     `json:"id"`
	URL            string                     `json:"url"`
	CreatedTime    time.Time                  `json:"created_time"`
	LastEditedTime time.Time                  `json:"last_edited_time"`
	Object         string                     `json:"object"` // "page" or "database"
	Properties     map[string]notionProperty  `json:"properties"`
	Parent         map[string]interface{}     `json:"parent"`
	CreatedBy      map[string]json.RawMessage `json:"created_by"`
	LastEditedBy   struct {
		ID string `json:"id"`
	} `json:"last_edited_by"`
	// Archived / InTrash: deleted in Notion (the search API normally omits
	// such pages; when it does return one it is a tombstone).
	Archived bool `json:"archived"`
	InTrash  bool `json:"in_trash"`
}

type notionProperty struct {
	Type  string `json:"type"`
	Title []struct {
		PlainText string `json:"plain_text"`
	} `json:"title"`
}

func (pg notionPage) title() string {
	for _, prop := range pg.Properties {
		if prop.Type == "title" && len(prop.Title) > 0 {
			var b strings.Builder
			for _, t := range prop.Title {
				b.WriteString(t.PlainText)
			}
			if b.Len() > 0 {
				return b.String()
			}
		}
	}
	return "Untitled"
}

// SyncDocuments searches every page the integration has been shared with,
// newest-edited first. Pages edited since the checkpoint (within the first
// maxPages search pages) are fetched and flattened into plain text; the
// search then continues to the end, ids only, so a COMPLETE listing lets the
// knowledge layer trash pages deleted (or unshared) in Notion. Archived
// pages the search returns are reported as deleted.
func (p *NotionProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	cur := parsePaged(cp.CheckpointValue)
	var checkpointTime time.Time
	if cur.Since != "" {
		checkpointTime, _ = time.Parse(time.RFC3339, cur.Since)
	}

	res := &domain.SyncResult{ObjectType: "documents"}
	newest := checkpointTime
	if t, err := time.Parse(time.RFC3339, cur.Newest); err == nil && t.After(newest) {
		newest = t
	}
	const (
		maxPages     = 10 // 10 * 100 = 1,000 pages fetched per batch
		maxListPages = 50 // listing cap: 5,000 pages
	)
	// A backfill batch resumes the content pass where the previous batch
	// stopped; it reads content only (a listing that didn't start at the
	// top is never complete).
	cursor := cur.Page
	resuming := cursor != ""
	listPages := maxListPages
	if resuming {
		listPages = maxPages
	}
	contentNext := ""
	reachedCheckpoint := false
	complete := false

	for page := 0; page < listPages; page++ {
		reqBody := map[string]interface{}{
			"filter":    map[string]string{"value": "page", "property": "object"},
			"sort":      map[string]string{"direction": "descending", "timestamp": "last_edited_time"},
			"page_size": 100,
		}
		if cursor != "" {
			reqBody["start_cursor"] = cursor
		}

		var result notionSearchResult
		if err := p.post(ctx, "/search", reqBody, &result); err != nil {
			if page < maxPages && !reachedCheckpoint {
				// Still gathering content: fail the run (the checkpoint must
				// not move past pages that were never read).
				return nil, fmt.Errorf("notion: search: %w", err)
			}
			break // the listing pass failed: content stands, no reconciliation
		}

		for _, pg := range result.Results {
			if pg.Object != "page" {
				continue
			}
			id := "notion-" + pg.ID
			if pg.Archived || pg.InTrash {
				res.Deleted = append(res.Deleted, id)
				continue
			}
			res.ListedIDs = append(res.ListedIDs, id)
			if reachedCheckpoint || page >= maxPages {
				continue
			}
			if !checkpointTime.IsZero() && !pg.LastEditedTime.After(checkpointTime) {
				reachedCheckpoint = true
				continue
			}
			if pg.LastEditedTime.After(newest) {
				newest = pg.LastEditedTime
			}

			content, err := p.pageContent(ctx, pg.ID)
			if err != nil {
				content = "" // don't fail the whole sync over one unreadable page
			}
			res.Documents = append(res.Documents, &domain.CanonicalDocument{
				ExternalID:  id,
				Title:       pg.title(),
				Content:     content,
				ContentType: "text/plain",
				Size:        int64(len(content)),
				SourceURL:   pg.URL,
				Author:      p.userName(ctx, pg.LastEditedBy.ID),
				Tags:        []string{"notion"},
				Metadata:    map[string]string{"notion_page_id": pg.ID},
				CreatedAt:   pg.CreatedTime,
				UpdatedAt:   pg.LastEditedTime,
			})
		}

		if !result.HasMore || result.NextCursor == nil {
			complete = true
			break
		}
		cursor = *result.NextCursor
		if page == maxPages-1 && !reachedCheckpoint {
			contentNext = cursor // content left for the next batch
		}
	}
	if resuming {
		complete = false
	}

	newestValue := cur.Since
	if !newest.IsZero() {
		newestValue = newest.UTC().Format(time.RFC3339)
	}
	res.NewCheckpoint, res.HasMore = cur.next(contentNext, newestValue)
	res.ItemsTotal = len(res.Documents)
	res.ListingComplete = complete
	if !complete {
		res.ListedIDs = nil
		// Notion's listing is the very search walk the content pass rides,
		// so unlike the providers whose listing is its own paged API it is
		// not yet carried into the next batch: a search larger than
		// maxListPages, or a content backfill that spanned batches, yields no
		// complete listing. Reconciliation is skipped rather than faked, and
		// surfaced so the gap is not silent. Making it resumable needs a
		// dedicated ids-only search pass; until then Notion reconciles
		// deletions only when one batch enumerates the whole search.
		res.ListingTruncated = true
	}
	return res, nil
}

// userName resolves a Notion user id to a display name (cached; "" when it
// can't be read — bots, missing user:read capability).
func (p *NotionProvider) userName(ctx context.Context, id string) string {
	if id == "" {
		return ""
	}
	if p.users == nil {
		p.users = map[string]string{}
	}
	if n, ok := p.users[id]; ok {
		return n
	}
	var u struct {
		Name   string `json:"name"`
		Person struct {
			Email string `json:"email"`
		} `json:"person"`
	}
	name := ""
	if err := p.get(ctx, "/users/"+id, &u); err == nil {
		name = u.Name
		if name == "" {
			name = u.Person.Email
		}
	}
	p.users[id] = name
	return name
}

// pageContent flattens a page's top-level block children into plain text.
// Nested children (e.g. a paragraph's own sub-blocks) are one level deep —
// enough for the vast majority of real-world Notion pages without an
// unbounded recursive fetch per page.
func (p *NotionProvider) pageContent(ctx context.Context, pageID string) (string, error) {
	var result struct {
		Results []notionBlock `json:"results"`
		HasMore bool          `json:"has_more"`
	}
	if err := p.get(ctx, "/blocks/"+pageID+"/children?page_size=100", &result); err != nil {
		return "", err
	}
	var b strings.Builder
	for _, blk := range result.Results {
		if text := blk.text(); text != "" {
			b.WriteString(text)
			b.WriteString("\n")
		}
	}
	return b.String(), nil
}

type notionBlock struct {
	Type string `json:"type"`
	// Each of these mirrors the shape Notion returns for that block type —
	// only the rich_text array is needed to extract plain text.
	Paragraph        *notionRichTextBlock `json:"paragraph,omitempty"`
	Heading1         *notionRichTextBlock `json:"heading_1,omitempty"`
	Heading2         *notionRichTextBlock `json:"heading_2,omitempty"`
	Heading3         *notionRichTextBlock `json:"heading_3,omitempty"`
	BulletedListItem *notionRichTextBlock `json:"bulleted_list_item,omitempty"`
	NumberedListItem *notionRichTextBlock `json:"numbered_list_item,omitempty"`
	ToDo             *notionRichTextBlock `json:"to_do,omitempty"`
	Quote            *notionRichTextBlock `json:"quote,omitempty"`
	Code             *notionRichTextBlock `json:"code,omitempty"`
}

type notionRichTextBlock struct {
	RichText []struct {
		PlainText string `json:"plain_text"`
	} `json:"rich_text"`
}

func (blk notionBlock) text() string {
	var rt *notionRichTextBlock
	switch blk.Type {
	case "paragraph":
		rt = blk.Paragraph
	case "heading_1":
		rt = blk.Heading1
	case "heading_2":
		rt = blk.Heading2
	case "heading_3":
		rt = blk.Heading3
	case "bulleted_list_item":
		rt = blk.BulletedListItem
	case "numbered_list_item":
		rt = blk.NumberedListItem
	case "to_do":
		rt = blk.ToDo
	case "quote":
		rt = blk.Quote
	case "code":
		rt = blk.Code
	default:
		return ""
	}
	if rt == nil {
		return ""
	}
	var b strings.Builder
	for _, t := range rt.RichText {
		b.WriteString(t.PlainText)
	}
	return b.String()
}

// ─── HTTP helpers ─────────────────────────────────────────────────────────────

func (p *NotionProvider) get(ctx context.Context, path string, out interface{}) error {
	return p.do(ctx, http.MethodGet, path, nil, out)
}

func (p *NotionProvider) post(ctx context.Context, path string, body interface{}, out interface{}) error {
	return p.do(ctx, http.MethodPost, path, body, out)
}

func (p *NotionProvider) do(ctx context.Context, method, path string, body interface{}, out interface{}) error {
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, p.apiBase+path, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Notion-Version", "2022-06-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return domain.NewHTTPError("notion "+path, resp, respBody)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(respBody, out)
}
