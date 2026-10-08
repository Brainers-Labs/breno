package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"company-brain/api/internal/connector/domain"
)

// GitLabProvider syncs GitLab repositories, merge requests, and issues.
//
// Configuration keys:
//   - "project": "namespace/project" (required) — GitLab's URL-encoded
//     project path, e.g. "my-group/my-repo"
//   - "base_url": self-managed GitLab instance URL (optional, defaults to
//     https://gitlab.com)
//
// Credential payload (ConnectorCredential.EncryptedPayload, JSON):
//   - {"token": "<personal or project access token>"}
type GitLabProvider struct {
	baseProvider
	token   string
	project string
	baseURL string
	client  *http.Client
}

func NewGitLabProvider() *GitLabProvider {
	return &GitLabProvider{
		baseURL: "https://gitlab.com",
		client:  &http.Client{Timeout: 30 * time.Second},
	}
}

func (p *GitLabProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "gitlab",
		DisplayName:      "GitLab",
		Version:          "1.0.0",
		APIVersion:       "v4",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync GitLab repositories, merge requests, issues, and wiki pages.",
		LogoURL:          "https://about.gitlab.com/images/press/logo/png/gitlab-icon-rgb.png",
		Scopes:           []string{"read_api", "read_repository"},
		SupportedObjects: []string{"repositories", "issues", "documents"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 60, BurstSize: 10},
		Capabilities:     p.Capabilities(),
		Implemented:      true,
	}
}

func (p *GitLabProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsPAT:         true,
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsWebhook:     true,
		SupportsIncremental: true,
		IngestKinds:         []string{"issues"},
	}
}

func (p *GitLabProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if cfg == nil || cfg.Config == nil {
		return fmt.Errorf("gitlab: missing configuration")
	}
	proj, _ := cfg.Config["project"].(string)
	if proj == "" {
		return fmt.Errorf(`gitlab: config "project" (namespace/project) is required`)
	}
	p.project = proj
	if u, ok := cfg.Config["base_url"].(string); ok && u != "" {
		p.baseURL = strings.TrimRight(u, "/")
	}
	return nil
}

func (p *GitLabProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	if cred == nil || len(cred.EncryptedPayload) == 0 {
		return fmt.Errorf("gitlab: no credential configured")
	}
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(cred.EncryptedPayload, &payload); err != nil {
		return fmt.Errorf("gitlab: invalid credential payload: %w", err)
	}
	if payload.Token == "" {
		return fmt.Errorf("gitlab: credential payload has no token")
	}
	p.token = payload.Token
	return nil
}

func (p *GitLabProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("gitlab: no token configured")
	}
	var user struct {
		Username string `json:"username"`
	}
	if err := p.get(ctx, "/api/v4/user", &user); err != nil {
		return fmt.Errorf("gitlab: token validation failed: %w", err)
	}
	return nil
}

func (p *GitLabProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return nil, NotImplementedError("gitlab documents (use SyncRepositories/SyncIssues instead)")
}

type gitlabProject struct {
	ID                int       `json:"id"`
	PathWithNamespace string    `json:"path_with_namespace"`
	Description       string    `json:"description"`
	WebURL            string    `json:"web_url"`
	LastActivityAt    time.Time `json:"last_activity_at"`
	DefaultBranch     string    `json:"default_branch"`
}

// SyncRepositories surfaces this connector's one configured project as a
// single repository record — mirroring GitHub's per-repo connector model.
func (p *GitLabProvider) SyncRepositories(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	var proj gitlabProject
	if err := p.get(ctx, "/api/v4/projects/"+url.PathEscape(p.project), &proj); err != nil {
		return nil, fmt.Errorf("gitlab: fetch project: %w", err)
	}

	newCheckpoint := proj.LastActivityAt.UTC().Format(time.RFC3339)
	if cp.CheckpointValue == newCheckpoint {
		return &domain.SyncResult{ObjectType: "repositories", NewCheckpoint: newCheckpoint, ItemsSkipped: 1}, nil
	}

	doc := &domain.CanonicalDocument{
		ExternalID:  fmt.Sprintf("gitlab-repo-%d", proj.ID),
		Title:       proj.PathWithNamespace,
		Content:     proj.Description,
		ContentType: "text/plain",
		SourceURL:   proj.WebURL,
		Tags:        []string{"gitlab", "repository"},
		Metadata:    map[string]string{"project": proj.PathWithNamespace, "default_branch": proj.DefaultBranch},
		UpdatedAt:   proj.LastActivityAt,
	}
	return &domain.SyncResult{
		ObjectType:    "repositories",
		Documents:     []*domain.CanonicalDocument{doc},
		NewCheckpoint: newCheckpoint,
		ItemsTotal:    1,
	}, nil
}

type gitlabIssue struct {
	IID         int                        `json:"iid"`
	Title       string                     `json:"title"`
	Description string                     `json:"description"`
	State       string                     `json:"state"`
	WebURL      string                     `json:"web_url"`
	Labels      []string                   `json:"labels"`
	Author      struct{ Username string }  `json:"author"`
	Assignee    *struct{ Username string } `json:"assignee"`
	CreatedAt   time.Time                  `json:"created_at"`
	UpdatedAt   time.Time                  `json:"updated_at"`
}

// SyncIssues pulls issues updated since the checkpoint (RFC3339), newest
// first, via GitLab's per_page/page pagination.
func (p *GitLabProvider) SyncIssues(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	q := url.Values{"per_page": {"50"}, "order_by": {"updated_at"}, "sort": {"desc"}}
	cur := parsePaged(cp.CheckpointValue)
	if cur.Since != "" {
		q.Set("updated_after", cur.Since)
	}

	var issues []*domain.CanonicalIssue
	newest := cur.newestOf()
	page := 1
	if n, err := strconv.Atoi(cur.Page); err == nil && n > 1 {
		page = n // resume where a previous batch left off
	}
	const maxPages = 10 // per batch; more batches while HasMore
	nextPage := ""

	for end := page + maxPages; page < end; page++ {
		nextPage = strconv.Itoa(page + 1)
		q.Set("page", fmt.Sprintf("%d", page))
		var raw []gitlabIssue
		if err := p.get(ctx, "/api/v4/projects/"+url.PathEscape(p.project)+"/issues?"+q.Encode(), &raw); err != nil {
			return nil, fmt.Errorf("gitlab: fetch issues: %w", err)
		}
		if len(raw) == 0 {
			nextPage = ""
			break
		}
		for _, it := range raw {
			var assignee *string
			if it.Assignee != nil {
				assignee = &it.Assignee.Username
			}
			issues = append(issues, &domain.CanonicalIssue{
				ExternalID:  fmt.Sprintf("gitlab-issue-%s-%d", p.project, it.IID),
				Title:       it.Title,
				Description: it.Description,
				Status:      it.State,
				AssigneeID:  assignee,
				ReporterID:  it.Author.Username,
				Labels:      it.Labels,
				Metadata:    map[string]string{"project": p.project, "web_url": it.WebURL},
				CreatedAt:   it.CreatedAt,
				UpdatedAt:   it.UpdatedAt,
			})
			if ts := it.UpdatedAt.UTC().Format(time.RFC3339); ts > newest {
				newest = ts
			}
		}
		if len(raw) < 50 {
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

func (p *GitLabProvider) get(ctx context.Context, path string, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("PRIVATE-TOKEN", p.token)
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
		return domain.NewHTTPError("gitlab "+path, resp, body)
	}
	return json.Unmarshal(body, out)
}

// ---- Linear ----

// LinearProvider syncs Linear issues, projects, and cycles via its GraphQL API.
//
// Credential payload (ConnectorCredential.EncryptedPayload, JSON):
//   - {"api_key": "<Linear personal API key>"}
type LinearProvider struct {
	baseProvider
	apiKey string
	client *http.Client
}

func NewLinearProvider() *LinearProvider {
	return &LinearProvider{client: &http.Client{Timeout: 30 * time.Second}}
}

func (p *LinearProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "linear",
		DisplayName:      "Linear",
		Version:          "1.0.0",
		APIVersion:       "graphql",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Linear issues, projects, and team cycles into the knowledge base.",
		LogoURL:          "https://linear.app/favicon.ico",
		Scopes:           []string{"read"},
		SupportedObjects: []string{"issues"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 120, BurstSize: 20},
		Capabilities:     p.Capabilities(),
		Implemented:      true,
	}
}

func (p *LinearProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsAPIKey:      true,
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsWebhook:     true,
		SupportsIncremental: true,
		IngestKinds:         []string{"issues"},
	}
}

func (p *LinearProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *LinearProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	if cred == nil || len(cred.EncryptedPayload) == 0 {
		return fmt.Errorf("linear: no credential configured")
	}
	var payload struct {
		APIKey string `json:"api_key"`
	}
	if err := json.Unmarshal(cred.EncryptedPayload, &payload); err != nil {
		return fmt.Errorf("linear: invalid credential payload: %w", err)
	}
	if payload.APIKey == "" {
		return fmt.Errorf("linear: credential payload has no api_key")
	}
	p.apiKey = payload.APIKey
	return nil
}

func (p *LinearProvider) Validate(ctx context.Context) error {
	if p.apiKey == "" {
		return fmt.Errorf("linear: no api key configured")
	}
	var resp struct {
		Data struct {
			Viewer struct{ ID string } `json:"viewer"`
		} `json:"data"`
	}
	if err := p.graphQL(ctx, `query { viewer { id } }`, nil, &resp); err != nil {
		return fmt.Errorf("linear: key validation failed: %w", err)
	}
	return nil
}

func (p *LinearProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return nil, NotImplementedError("linear documents (use SyncIssues instead)")
}

const linearIssuesQuery = `
query Issues($after: String, $updatedSince: DateTimeOrDuration) {
  issues(
    first: 50
    after: $after
    filter: { updatedAt: { gte: $updatedSince } }
    orderBy: updatedAt
  ) {
    nodes {
      id
      identifier
      title
      description
      priorityLabel
      url
      labels { nodes { name } }
      assignee { id }
      creator { id }
      state { name }
      createdAt
      updatedAt
    }
    pageInfo { hasNextPage endCursor }
  }
}`

type linearIssueNode struct {
	ID            string `json:"id"`
	Identifier    string `json:"identifier"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	PriorityLabel string `json:"priorityLabel"`
	URL           string `json:"url"`
	Labels        struct {
		Nodes []struct{ Name string } `json:"nodes"`
	} `json:"labels"`
	Assignee  *struct{ ID string }  `json:"assignee"`
	Creator   *struct{ ID string }  `json:"creator"`
	State     struct{ Name string } `json:"state"`
	CreatedAt time.Time             `json:"createdAt"`
	UpdatedAt time.Time             `json:"updatedAt"`
}

// SyncIssues pulls issues updated since the checkpoint via Linear's GraphQL
// API, cursor-paginated.
func (p *LinearProvider) SyncIssues(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	cur := parsePaged(cp.CheckpointValue)
	updatedSince := cur.Since
	if updatedSince == "" {
		updatedSince = time.Unix(0, 0).UTC().Format(time.RFC3339)
	}

	var issues []*domain.CanonicalIssue
	newest := cur.newestOf()
	cursor := cur.Page  // resume where a previous batch left off
	const maxPages = 10 // per batch; more batches while HasMore

	for page := 0; page < maxPages; page++ {
		vars := map[string]interface{}{"updatedSince": updatedSince}
		if cursor != "" {
			vars["after"] = cursor
		}

		var resp struct {
			Data struct {
				Issues struct {
					Nodes    []linearIssueNode `json:"nodes"`
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
				} `json:"issues"`
			} `json:"data"`
			Errors []struct{ Message string } `json:"errors"`
		}
		if err := p.graphQL(ctx, linearIssuesQuery, vars, &resp); err != nil {
			return nil, fmt.Errorf("linear: fetch issues: %w", err)
		}
		if len(resp.Errors) > 0 {
			return nil, fmt.Errorf("linear: graphql error: %s", resp.Errors[0].Message)
		}

		for _, it := range resp.Data.Issues.Nodes {
			var labels []string
			for _, l := range it.Labels.Nodes {
				labels = append(labels, l.Name)
			}
			var assignee *string
			if it.Assignee != nil {
				assignee = &it.Assignee.ID
			}
			reporter := ""
			if it.Creator != nil {
				reporter = it.Creator.ID
			}
			issues = append(issues, &domain.CanonicalIssue{
				ExternalID:  "linear-" + it.ID,
				Title:       it.Title,
				Description: it.Description,
				Status:      it.State.Name,
				Priority:    it.PriorityLabel,
				AssigneeID:  assignee,
				ReporterID:  reporter,
				Labels:      labels,
				Metadata:    map[string]string{"identifier": it.Identifier, "url": it.URL},
				CreatedAt:   it.CreatedAt,
				UpdatedAt:   it.UpdatedAt,
			})
			if ts := it.UpdatedAt.UTC().Format(time.RFC3339); ts > newest {
				newest = ts
			}
		}

		if !resp.Data.Issues.PageInfo.HasNextPage || resp.Data.Issues.PageInfo.EndCursor == "" {
			cursor = ""
			break
		}
		cursor = resp.Data.Issues.PageInfo.EndCursor
	}
	checkpoint, hasMore := cur.next(cursor, newest)

	return &domain.SyncResult{
		ObjectType:    "issues",
		Issues:        issues,
		NewCheckpoint: checkpoint,
		HasMore:       hasMore,
		ItemsTotal:    len(issues),
	}, nil
}

func (p *LinearProvider) graphQL(ctx context.Context, query string, variables map[string]interface{}, out interface{}) error {
	reqBody, err := json.Marshal(map[string]interface{}{"query": query, "variables": variables})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.linear.app/graphql", bytes.NewReader(reqBody))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", p.apiKey)
	req.Header.Set("Content-Type", "application/json")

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
		return domain.NewHTTPError("linear graphql", resp, body)
	}
	return json.Unmarshal(body, out)
}
