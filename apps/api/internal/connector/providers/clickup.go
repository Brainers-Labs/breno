package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"company-brain/api/internal/connector/domain"
)

// ClickUpProvider syncs tasks from one configured ClickUp list.
//
// Configuration keys:
//   - "list_id": the ClickUp list to sync (required)
//
// Credential payload (ConnectorCredential.EncryptedPayload, JSON):
//   - {"token": "<personal API token or OAuth access token>"} — ClickUp
//     sends this raw in the Authorization header (no "Bearer " prefix) for
//     both token types.
type ClickUpProvider struct {
	baseProvider
	token  string
	listID string
	client *http.Client
}

func NewClickUpProvider() *ClickUpProvider {
	return &ClickUpProvider{client: &http.Client{Timeout: 30 * time.Second}}
}

func (p *ClickUpProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "clickup",
		DisplayName:      "ClickUp",
		Version:          "1.0.0",
		APIVersion:       "2",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync ClickUp tasks, docs, and sprints.",
		LogoURL:          "https://clickup.com/landing/images/for-brand/logo-v3-clickup-symbol_color.png",
		Scopes:           []string{"default"},
		SupportedObjects: []string{"issues"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 100, BurstSize: 15},
		Capabilities:     p.Capabilities(),
		Implemented:      true,
	}
}

func (p *ClickUpProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsAPIKey:      true,
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsWebhook:     true,
		SupportsIncremental: true,
		IngestKinds:         []string{"issues"},
	}
}

func (p *ClickUpProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if cfg == nil || cfg.Config == nil {
		return fmt.Errorf("clickup: missing configuration")
	}
	id, _ := cfg.Config["list_id"].(string)
	if id == "" {
		return fmt.Errorf(`clickup: config "list_id" is required`)
	}
	p.listID = id
	return nil
}

func (p *ClickUpProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	if cred == nil || len(cred.EncryptedPayload) == 0 {
		return fmt.Errorf("clickup: no credential configured")
	}
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(cred.EncryptedPayload, &payload); err != nil {
		return fmt.Errorf("clickup: invalid credential payload: %w", err)
	}
	if payload.Token == "" {
		return fmt.Errorf("clickup: credential payload has no token")
	}
	p.token = payload.Token
	return nil
}

func (p *ClickUpProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("clickup: no token configured")
	}
	var user struct {
		User struct{ ID int } `json:"user"`
	}
	if err := p.get(ctx, "/user", &user); err != nil {
		return fmt.Errorf("clickup: token validation failed: %w", err)
	}
	return nil
}

func (p *ClickUpProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return nil, NotImplementedError("clickup documents (use SyncIssues instead)")
}

type clickupTask struct {
	ID          string                     `json:"id"`
	Name        string                     `json:"name"`
	Description string                     `json:"description"`
	URL         string                     `json:"url"`
	Status      struct{ Status string }    `json:"status"`
	Priority    *struct{ Priority string } `json:"priority"`
	Assignees   []struct{ ID int }         `json:"assignees"`
	Creator     struct{ ID int }           `json:"creator"`
	Tags        []struct{ Name string }    `json:"tags"`
	DateCreated string                     `json:"date_created"` // unix millis, as a string
	DateUpdated string                     `json:"date_updated"`
}

// SyncIssues pulls tasks from the configured list, updated since the
// checkpoint. ClickUp's date filters are unix milliseconds, so the
// checkpoint is stored/compared in that form rather than RFC3339.
func (p *ClickUpProvider) SyncIssues(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	q := "include_closed=true&order_by=updated&reverse=true"
	cur := parsePaged(cp.CheckpointValue)
	if cur.Since != "" {
		q += "&date_updated_gt=" + cur.Since
	}

	var issues []*domain.CanonicalIssue
	newest := cur.newestOf()
	page, _ := strconv.Atoi(cur.Page) // resume where a previous batch left off
	const maxPages = 10               // per batch; the engine runs more batches while HasMore
	nextPage := ""

	for end := page + maxPages; page < end; page++ {
		nextPage = strconv.Itoa(page + 1)
		var result struct {
			Tasks    []clickupTask `json:"tasks"`
			LastPage bool          `json:"last_page"`
		}
		pagedQ := fmt.Sprintf("%s&page=%d", q, page)
		if err := p.get(ctx, "/list/"+p.listID+"/task?"+pagedQ, &result); err != nil {
			return nil, fmt.Errorf("clickup: fetch tasks: %w", err)
		}
		if len(result.Tasks) == 0 {
			nextPage = ""
			break
		}

		for _, t := range result.Tasks {
			var labels []string
			for _, tag := range t.Tags {
				labels = append(labels, tag.Name)
			}
			var assignee *string
			if len(t.Assignees) > 0 {
				id := strconv.Itoa(t.Assignees[0].ID)
				assignee = &id
			}
			priority := ""
			if t.Priority != nil {
				priority = t.Priority.Priority
			}
			issues = append(issues, &domain.CanonicalIssue{
				ExternalID:  "clickup-" + t.ID,
				Title:       t.Name,
				Description: t.Description,
				Status:      t.Status.Status,
				Priority:    priority,
				AssigneeID:  assignee,
				ReporterID:  strconv.Itoa(t.Creator.ID),
				Labels:      labels,
				Metadata:    map[string]string{"list_id": p.listID, "url": t.URL},
				CreatedAt:   millisToTime(t.DateCreated),
				UpdatedAt:   millisToTime(t.DateUpdated),
			})
			if t.DateUpdated > newest {
				newest = t.DateUpdated
			}
		}

		if result.LastPage {
			nextPage = ""
			break
		}
	}
	checkpoint, hasMore := cur.next(nextPage, newest)

	return &domain.SyncResult{
		ObjectType:    "issues",
		Issues:        issues,
		NewCheckpoint: checkpoint,
		HasMore:       hasMore,
		ItemsTotal:    len(issues),
	}, nil
}

func millisToTime(s string) time.Time {
	ms, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}

func (p *ClickUpProvider) get(ctx context.Context, path string, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.clickup.com/api/v2"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", p.token)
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
		return domain.NewHTTPError("clickup "+path, resp, body)
	}
	return json.Unmarshal(body, out)
}
