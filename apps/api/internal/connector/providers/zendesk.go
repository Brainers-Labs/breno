package providers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"company-brain/api/internal/connector/domain"
)

// ZendeskProvider syncs Zendesk support tickets.
//
// Configuration keys:
//   - "subdomain": your Zendesk subdomain, e.g. "acme" for
//     acme.zendesk.com (required)
//
// Credential payload (ConnectorCredential.EncryptedPayload, JSON):
//   - {"email": "you@company.com", "token": "<API token>"} — Zendesk's
//     token auth uses HTTP Basic with "{email}/token" as the username.
type ZendeskProvider struct {
	baseProvider
	email     string
	token     string
	subdomain string
	client    *http.Client
}

func NewZendeskProvider() *ZendeskProvider {
	return &ZendeskProvider{client: &http.Client{Timeout: 30 * time.Second}}
}

func (p *ZendeskProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "zendesk",
		DisplayName:      "Zendesk",
		Version:          "1.0.0",
		APIVersion:       "v2",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Zendesk support tickets and knowledge base articles.",
		LogoURL:          "https://d1eipm3vz40hy0.cloudfront.net/images/favicons/favicon-32.png",
		Scopes:           []string{"tickets:read"},
		SupportedObjects: []string{"issues"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 200, BurstSize: 20},
		Capabilities:     p.Capabilities(),
		Implemented:      true,
	}
}

func (p *ZendeskProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPAT:         true,
		SupportsPolling:     true,
		SupportsIncremental: true,
		IngestKinds:         []string{"issues"},
		DeletionSync:        true,
	}
}

func (p *ZendeskProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if cfg == nil || cfg.Config == nil {
		return fmt.Errorf("zendesk: missing configuration")
	}
	sub, _ := cfg.Config["subdomain"].(string)
	if sub == "" {
		return fmt.Errorf(`zendesk: config "subdomain" is required`)
	}
	p.subdomain = sub
	return nil
}

func (p *ZendeskProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	if cred == nil || len(cred.EncryptedPayload) == 0 {
		return fmt.Errorf("zendesk: no credential configured")
	}
	var payload struct {
		Email string `json:"email"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal(cred.EncryptedPayload, &payload); err != nil {
		return fmt.Errorf("zendesk: invalid credential payload: %w", err)
	}
	if payload.Email == "" || payload.Token == "" {
		return fmt.Errorf("zendesk: credential payload requires both email and token")
	}
	p.email = payload.Email
	p.token = payload.Token
	return nil
}

func (p *ZendeskProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("zendesk: no token configured")
	}
	var me struct {
		User struct{ ID int64 } `json:"user"`
	}
	if err := p.get(ctx, "/api/v2/users/me.json", &me); err != nil {
		return fmt.Errorf("zendesk: token validation failed: %w", err)
	}
	return nil
}

func (p *ZendeskProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return nil, NotImplementedError("zendesk documents (use SyncIssues instead)")
}

type zendeskTicket struct {
	ID          int64     `json:"id"`
	Subject     string    `json:"subject"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	Priority    string    `json:"priority"`
	RequesterID int64     `json:"requester_id"`
	AssigneeID  *int64    `json:"assignee_id"`
	Tags        []string  `json:"tags"`
	URL         string    `json:"url"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type zendeskIncrementalResult struct {
	Tickets     []zendeskTicket `json:"tickets"`
	EndOfStream bool            `json:"end_of_stream"`
	AfterCursor string          `json:"after_cursor"`
	AfterURL    string          `json:"after_url"`
}

// SyncIssues pulls tickets via Zendesk's cursor-based incremental export
// API — the only endpoint Zendesk guarantees won't skip tickets updated
// mid-page, which the plain ticket-list endpoint can't promise.
func (p *ZendeskProvider) SyncIssues(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	var path string
	if cp.CheckpointValue == "" {
		path = fmt.Sprintf("/api/v2/incremental/tickets/cursor.json?start_time=%d", time.Now().Add(-24*time.Hour).Unix())
	} else {
		path = fmt.Sprintf("/api/v2/incremental/tickets/cursor.json?cursor=%s", cp.CheckpointValue)
	}

	var issues []*domain.CanonicalIssue
	var deleted []string
	cursor := cp.CheckpointValue
	const maxPages = 5

	for page := 0; page < maxPages; page++ {
		var result zendeskIncrementalResult
		if err := p.get(ctx, path, &result); err != nil {
			return nil, fmt.Errorf("zendesk: incremental export: %w", err)
		}

		for _, t := range result.Tickets {
			if t.Status == "deleted" {
				// The incremental export reports deleted tickets with this
				// status (solved/closed are not deletions).
				deleted = append(deleted, fmt.Sprintf("zendesk-%d", t.ID))
				continue
			}
			var assignee *string
			if t.AssigneeID != nil {
				id := fmt.Sprintf("%d", *t.AssigneeID)
				assignee = &id
			}
			issues = append(issues, &domain.CanonicalIssue{
				ExternalID:  fmt.Sprintf("zendesk-%d", t.ID),
				Title:       t.Subject,
				Description: t.Description,
				Status:      t.Status,
				Priority:    t.Priority,
				AssigneeID:  assignee,
				ReporterID:  fmt.Sprintf("%d", t.RequesterID),
				Labels:      t.Tags,
				SourceURL:   fmt.Sprintf("https://%s.zendesk.com/agent/tickets/%d", p.subdomain, t.ID),
				Metadata:    map[string]string{"subdomain": p.subdomain, "url": t.URL},
				CreatedAt:   t.CreatedAt,
				UpdatedAt:   t.UpdatedAt,
			})
		}

		cursor = result.AfterCursor
		if result.EndOfStream || cursor == "" {
			break
		}
		path = fmt.Sprintf("/api/v2/incremental/tickets/cursor.json?cursor=%s", cursor)
	}

	return &domain.SyncResult{
		ObjectType:    "issues",
		Issues:        issues,
		Deleted:       deleted,
		NewCheckpoint: cursor,
		ItemsTotal:    len(issues),
	}, nil
}

func (p *ZendeskProvider) get(ctx context.Context, path string, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+p.subdomain+".zendesk.com"+path, nil)
	if err != nil {
		return err
	}
	basic := base64.StdEncoding.EncodeToString([]byte(p.email + "/token:" + p.token))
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
	if resp.StatusCode == http.StatusTooManyRequests {
		return fmt.Errorf("zendesk: rate limited (retry-after %s)", resp.Header.Get("Retry-After"))
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("zendesk: %s returned %d: %.200s", path, resp.StatusCode, string(body))
	}
	return json.Unmarshal(body, out)
}
