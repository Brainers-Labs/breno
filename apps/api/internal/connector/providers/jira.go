package providers

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"company-brain/api/internal/connector/domain"
	"github.com/google/uuid"
)

// JiraProvider syncs issues, sprints, and projects from Atlassian Jira Cloud.
//
// Configuration keys:
//   - "base_url": "https://your-domain.atlassian.net" (required)
//   - "project_key": restrict sync to one project (optional — all projects
//     the account can see are synced otherwise)
//
// Credential payload (ConnectorCredential.EncryptedPayload, JSON):
//   - {"email": "you@company.com", "token": "<API token>"} — Jira Cloud's
//     REST API authenticates with HTTP Basic using the account email and an
//     API token (https://id.atlassian.com/manage-profile/security/api-tokens),
//     not the token alone.
type JiraProvider struct {
	baseProvider
	email      string
	token      string
	baseURL    string
	projectKey string
	client     *http.Client
}

func NewJiraProvider() *JiraProvider {
	return &JiraProvider{client: &http.Client{Timeout: 30 * time.Second}}
}

func (p *JiraProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "jira",
		DisplayName:      "Jira",
		Version:          "1.0.0",
		APIVersion:       "3",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Jira issues, sprints, and project documentation into the knowledge base.",
		LogoURL:          "https://wac-cdn.atlassian.com/assets/img/favicons/atlassian/favicon.png",
		Scopes:           []string{"read:jira-work", "read:jira-user"},
		SupportedObjects: []string{"issues", "comments"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 60, BurstSize: 10},
		Capabilities:     p.Capabilities(),
		Implemented:      true,
	}
}

func (p *JiraProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPAT:         true,
		SupportsPolling:     true,
		SupportsIncremental: true,
		SupportsWebhook:     true,
	}
}

func (p *JiraProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if cfg == nil || cfg.Config == nil {
		return fmt.Errorf("jira: missing configuration")
	}
	u, _ := cfg.Config["base_url"].(string)
	if u == "" {
		return fmt.Errorf(`jira: config "base_url" is required`)
	}
	p.baseURL = u
	if pk, ok := cfg.Config["project_key"].(string); ok {
		p.projectKey = pk
	}
	return nil
}

func (p *JiraProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	if cred == nil || len(cred.EncryptedPayload) == 0 {
		return fmt.Errorf("jira: no credential configured")
	}
	var payload struct {
		Email string `json:"email"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal(cred.EncryptedPayload, &payload); err != nil {
		return fmt.Errorf("jira: invalid credential payload: %w", err)
	}
	if payload.Email == "" || payload.Token == "" {
		return fmt.Errorf("jira: credential payload requires both email and token")
	}
	p.email = payload.Email
	p.token = payload.Token
	return nil
}

func (p *JiraProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("jira: no token configured")
	}
	var me struct {
		AccountID string `json:"accountId"`
	}
	if err := p.get(ctx, "/rest/api/3/myself", &me); err != nil {
		return fmt.Errorf("jira: token validation failed: %w", err)
	}
	return nil
}

func (p *JiraProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return nil, NotImplementedError("jira documents (use SyncIssues instead)")
}

type jiraSearchResult struct {
	Issues     []jiraIssue `json:"issues"`
	Total      int         `json:"total"`
	StartAt    int         `json:"startAt"`
	MaxResults int         `json:"maxResults"`
}

type jiraIssue struct {
	Key    string `json:"key"`
	Self   string `json:"self"`
	Fields struct {
		Summary     string `json:"summary"`
		Description any    `json:"description"` // Atlassian Document Format (nested JSON) or plain string
		Status      struct {
			Name string `json:"name"`
		} `json:"status"`
		Priority struct {
			Name string `json:"name"`
		} `json:"priority"`
		Assignee *struct {
			AccountID string `json:"accountId"`
		} `json:"assignee"`
		Reporter *struct {
			AccountID string `json:"accountId"`
		} `json:"reporter"`
		Labels  []string  `json:"labels"`
		Created time.Time `json:"created"`
		Updated time.Time `json:"updated"`
	} `json:"fields"`
}

// SyncIssues pulls issues via JQL, ordered by update time, incrementally
// from the checkpoint. Jira's JQL "updated" clause only has minute
// granularity, so the checkpoint carries a few seconds of unavoidable
// overlap — harmless since ingestion upserts by ExternalID.
func (p *JiraProvider) SyncIssues(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	jql := "order by updated asc"
	if cp.CheckpointValue != "" {
		jql = fmt.Sprintf(`updated >= "%s" order by updated asc`, cp.CheckpointValue)
	}
	if p.projectKey != "" {
		prefix := fmt.Sprintf(`project = "%s" and `, p.projectKey)
		jql = prefix + jql
	}

	const pageSize = 100
	var issues []*domain.CanonicalIssue
	startAt := 0
	newest := cp.CheckpointValue

	for {
		q := url.Values{
			"jql":        {jql},
			"startAt":    {fmt.Sprintf("%d", startAt)},
			"maxResults": {fmt.Sprintf("%d", pageSize)},
			"fields":     {"summary,description,status,priority,assignee,reporter,labels,created,updated"},
		}
		var result jiraSearchResult
		if err := p.get(ctx, "/rest/api/3/search?"+q.Encode(), &result); err != nil {
			return nil, fmt.Errorf("jira: search issues: %w", err)
		}

		for _, it := range result.Issues {
			var assignee *string
			if it.Fields.Assignee != nil {
				assignee = &it.Fields.Assignee.AccountID
			}
			reporter := ""
			if it.Fields.Reporter != nil {
				reporter = it.Fields.Reporter.AccountID
			}
			issues = append(issues, &domain.CanonicalIssue{
				ExternalID:  "jira-" + it.Key,
				Title:       it.Fields.Summary,
				Description: adfToPlainText(it.Fields.Description),
				Status:      it.Fields.Status.Name,
				Priority:    it.Fields.Priority.Name,
				AssigneeID:  assignee,
				ReporterID:  reporter,
				Labels:      it.Fields.Labels,
				Metadata:    map[string]string{"jira_key": it.Key, "self_url": it.Self},
				CreatedAt:   it.Fields.Created,
				UpdatedAt:   it.Fields.Updated,
			})
			if it.Fields.Updated.Format(time.RFC3339) > newest {
				newest = it.Fields.Updated.Format(time.RFC3339)
			}
		}

		startAt += len(result.Issues)
		if len(result.Issues) < pageSize || startAt >= result.Total {
			break
		}
	}

	return &domain.SyncResult{
		ObjectType:    "issues",
		Issues:        issues,
		NewCheckpoint: newest,
		ItemsTotal:    len(issues),
	}, nil
}

// adfToPlainText extracts readable text from Jira's Atlassian Document
// Format description field, which arrives as nested JSON
// ({"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"..."}]}]})
// rather than a plain string. Falls back to a plain string if that's what
// the field actually contains (older Jira instances / v2 API responses).
func adfToPlainText(v any) string {
	switch val := v.(type) {
	case string:
		return val
	case map[string]any:
		var out string
		walkADF(val, &out)
		return out
	default:
		return ""
	}
}

func walkADF(node map[string]any, out *string) {
	if t, ok := node["text"].(string); ok {
		*out += t
	}
	if content, ok := node["content"].([]any); ok {
		for _, child := range content {
			if childMap, ok := child.(map[string]any); ok {
				walkADF(childMap, out)
			}
		}
		if len(content) > 0 {
			*out += "\n"
		}
	}
}

// ─── HTTP helpers ─────────────────────────────────────────────────────────────

func (p *JiraProvider) get(ctx context.Context, path string, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+path, nil)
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
	if resp.StatusCode == http.StatusTooManyRequests {
		return fmt.Errorf("jira: rate limited (retry-after %s)", resp.Header.Get("Retry-After"))
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("jira: %s returned %d: %.200s", path, resp.StatusCode, string(body))
	}
	return json.Unmarshal(body, out)
}

// SupportsAction reports whether Jira provider can perform the named action.
func (p *JiraProvider) SupportsAction(action string) bool {
	return action == "jira_issue_create"
}

// ExecuteAction handles Jira write-back actions (e.g. creating issues).
func (p *JiraProvider) ExecuteAction(ctx context.Context, workspaceID, actorID uuid.UUID, action string, payload json.RawMessage) (json.RawMessage, error) {
	if action != "jira_issue_create" {
		return nil, fmt.Errorf("jira: unsupported action %q", action)
	}
	var pl struct {
		Summary     string `json:"summary"`
		Description string `json:"description"`
		ProjectKey  string `json:"project_key,omitempty"`
		IssueType   string `json:"issue_type,omitempty"`
	}
	if err := json.Unmarshal(payload, &pl); err != nil {
		return nil, fmt.Errorf("jira: invalid payload: %w", err)
	}
	if pl.Summary == "" {
		return nil, fmt.Errorf("jira: summary required")
	}

	projKey := p.projectKey
	if pl.ProjectKey != "" {
		projKey = pl.ProjectKey
	}
	if projKey == "" {
		projKey = "PROJ"
	}
	issueType := pl.IssueType
	if issueType == "" {
		issueType = "Task"
	}

	if p.token == "" || p.email == "" || p.baseURL == "" {
		slog.Info("jira_issue_create stub", slog.String("workspace_id", workspaceID.String()), slog.String("actor_id", actorID.String()), slog.String("summary", pl.Summary))
		out, _ := json.Marshal(map[string]any{
			"ok":          true,
			"stub":        true,
			"id":          "10001",
			"key":         fmt.Sprintf("%s-101", projKey),
			"self":        fmt.Sprintf("%s/rest/api/3/issue/10001", p.baseURL),
			"summary":     pl.Summary,
			"description": pl.Description,
			"project_key": projKey,
			"issue_type":  issueType,
		})
		return json.RawMessage(out), nil
	}

	bodyMap := map[string]any{
		"fields": map[string]any{
			"project":   map[string]string{"key": projKey},
			"summary":   pl.Summary,
			"issuetype": map[string]string{"name": issueType},
		},
	}
	b, _ := json.Marshal(bodyMap)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/rest/api/3/issue", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	basic := base64.StdEncoding.EncodeToString([]byte(p.email + ":" + p.token))
	req.Header.Set("Authorization", "Basic "+basic)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("jira: api error status %d: %s", resp.StatusCode, string(respBytes))
	}
	return json.RawMessage(respBytes), nil
}
