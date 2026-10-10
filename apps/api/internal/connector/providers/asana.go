package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"company-brain/api/internal/connector/domain"
)

// AsanaProvider syncs Asana tasks from one configured project.
//
// Configuration keys:
//   - "project_gid": the Asana project to sync (required) — Asana's task
//     list endpoint requires a project, tag, or assignee+workspace scope;
//     a single configured project mirrors the GitHub/GitLab connector model.
//
// Credential payload (ConnectorCredential.EncryptedPayload, JSON):
//   - {"token": "<personal access token or OAuth access token>"}
type AsanaProvider struct {
	baseProvider
	token      string
	projectGID string
	client     *http.Client
}

func NewAsanaProvider() *AsanaProvider {
	return &AsanaProvider{client: &http.Client{Timeout: 30 * time.Second}}
}

func (p *AsanaProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "asana",
		DisplayName:      "Asana",
		Version:          "1.0.0",
		APIVersion:       "1.0",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Asana tasks, projects, and portfolios.",
		LogoURL:          "https://luna1.co/6a3a10.png",
		Scopes:           []string{"default"},
		SupportedObjects: []string{"issues"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 150, BurstSize: 20},
		Capabilities:     p.Capabilities(),
		Implemented:      true,
	}
}

func (p *AsanaProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsPAT:         true,
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsWebhook:     true,
		SupportsIncremental: true,
		IngestKinds:         []string{"issues"},
	}
}

func (p *AsanaProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if cfg == nil || cfg.Config == nil {
		return fmt.Errorf("asana: missing configuration")
	}
	gid, _ := cfg.Config["project_gid"].(string)
	if gid == "" {
		return fmt.Errorf(`asana: config "project_gid" is required`)
	}
	p.projectGID = gid
	return nil
}

func (p *AsanaProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	if cred == nil || len(cred.EncryptedPayload) == 0 {
		return fmt.Errorf("asana: no credential configured")
	}
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(cred.EncryptedPayload, &payload); err != nil {
		return fmt.Errorf("asana: invalid credential payload: %w", err)
	}
	if payload.Token == "" {
		return fmt.Errorf("asana: credential payload has no token")
	}
	p.token = payload.Token
	return nil
}

func (p *AsanaProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("asana: no token configured")
	}
	var me struct {
		Data struct{ GID string } `json:"data"`
	}
	if err := p.get(ctx, "/users/me", &me); err != nil {
		return fmt.Errorf("asana: token validation failed: %w", err)
	}
	return nil
}

func (p *AsanaProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return nil, NotImplementedError("asana documents (use SyncIssues instead)")
}

type asanaTask struct {
	GID          string                  `json:"gid"`
	Name         string                  `json:"name"`
	Notes        string                  `json:"notes"`
	Completed    bool                    `json:"completed"`
	PermalinkURL string                  `json:"permalink_url"`
	Assignee     *struct{ GID string }   `json:"assignee"`
	CreatedBy    *struct{ GID string }   `json:"created_by"`
	Tags         []struct{ Name string } `json:"tags"`
	CreatedAt    time.Time               `json:"created_at"`
	ModifiedAt   time.Time               `json:"modified_at"`
}

type asanaTasksResult struct {
	Data     []asanaTask `json:"data"`
	NextPage *struct {
		Offset string `json:"offset"`
	} `json:"next_page"`
}

// SyncIssues pulls tasks from the configured project, modified since the
// checkpoint (RFC3339) — Asana's "modified_since" filter param takes it
// directly.
func (p *AsanaProvider) SyncIssues(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	q := url.Values{
		"opt_fields": {"name,notes,completed,permalink_url,assignee,created_by,tags.name,created_at,modified_at"},
		"limit":      {"100"},
	}
	cur := parsePaged(cp.CheckpointValue)
	if cur.Since != "" {
		q.Set("modified_since", cur.Since)
	}

	var issues []*domain.CanonicalIssue
	newest := cur.newestOf()
	offset := cur.Page  // resume a listing a previous batch left off
	const maxPages = 10 // per batch; the engine runs more batches while HasMore

	for page := 0; page < maxPages; page++ {
		if offset != "" {
			q.Set("offset", offset)
		}
		var result asanaTasksResult
		if err := p.get(ctx, "/projects/"+p.projectGID+"/tasks?"+q.Encode(), &result); err != nil {
			return nil, fmt.Errorf("asana: fetch tasks: %w", err)
		}

		for _, t := range result.Data {
			var labels []string
			for _, tag := range t.Tags {
				labels = append(labels, tag.Name)
			}
			var assignee *string
			if t.Assignee != nil {
				assignee = &t.Assignee.GID
			}
			reporter := ""
			if t.CreatedBy != nil {
				reporter = t.CreatedBy.GID
			}
			status := "incomplete"
			if t.Completed {
				status = "completed"
			}
			issues = append(issues, &domain.CanonicalIssue{
				ExternalID:  "asana-" + t.GID,
				Title:       t.Name,
				Description: t.Notes,
				Status:      status,
				AssigneeID:  assignee,
				ReporterID:  reporter,
				Labels:      labels,
				Metadata:    map[string]string{"project_gid": p.projectGID, "permalink_url": t.PermalinkURL},
				CreatedAt:   t.CreatedAt,
				UpdatedAt:   t.ModifiedAt,
			})
			if ts := t.ModifiedAt.UTC().Format(time.RFC3339); ts > newest {
				newest = ts
			}
		}

		if result.NextPage == nil || result.NextPage.Offset == "" {
			offset = ""
			break
		}
		offset = result.NextPage.Offset
	}
	checkpoint, hasMore := cur.next(offset, newest)

	return &domain.SyncResult{
		ObjectType:    "issues",
		Issues:        issues,
		NewCheckpoint: checkpoint,
		HasMore:       hasMore,
		ItemsTotal:    len(issues),
	}, nil
}

func (p *AsanaProvider) get(ctx context.Context, path string, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://app.asana.com/api/1.0"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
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
		return domain.NewHTTPError("asana "+path, resp, body)
	}
	return json.Unmarshal(body, out)
}
