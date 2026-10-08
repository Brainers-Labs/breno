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
	"strconv"
	"strings"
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
	// siteURL is the Jira site people open issues on (serverInfo.baseUrl),
	// resolved once per run; through Atlassian's API gateway baseURL is not
	// a browsable address.
	siteURL string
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
		IngestKinds:         []string{"issues"},
		DeletionSync:        true,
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
			AccountID   string `json:"accountId"`
			DisplayName string `json:"displayName"`
		} `json:"reporter"`
		Labels  []string `json:"labels"`
		Created jiraTime `json:"created"`
		Updated jiraTime `json:"updated"`
	} `json:"fields"`
}

// SyncIssues pulls issues via JQL, ordered by update time, incrementally
// from the checkpoint. Jira's JQL "updated" clause only has minute
// granularity, so the checkpoint carries a few seconds of unavoidable
// overlap — harmless since ingestion upserts by ExternalID.
func (p *JiraProvider) SyncIssues(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	jql := "order by updated asc"
	cur := parsePaged(cp.CheckpointValue)
	if cur.Since != "" {
		// JQL dates are "yyyy/MM/dd HH:mm" (minute granularity); the
		// checkpoint is RFC3339.
		since := cur.Since
		if t, err := time.Parse(time.RFC3339, since); err == nil {
			since = t.UTC().Format("2006/01/02 15:04")
		}
		jql = fmt.Sprintf(`updated >= "%s" order by updated asc`, since)
	}
	if p.projectKey != "" {
		prefix := fmt.Sprintf(`project = "%s" and `, p.projectKey)
		jql = prefix + jql
	}

	const (
		pageSize = 100
		maxPages = 20 // per batch (2,000 issues); more batches while HasMore
	)
	var issues []*domain.CanonicalIssue
	startAt, _ := strconv.Atoi(cur.Page) // resume where a previous batch left off
	newest := cur.newestOf()
	site := p.browseBase(ctx)
	next := ""

	for page := 0; page < maxPages; page++ {
		next = ""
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
			reporter, reporterName := "", ""
			if it.Fields.Reporter != nil {
				reporter, reporterName = it.Fields.Reporter.AccountID, it.Fields.Reporter.DisplayName
			}
			link := ""
			if site != "" {
				link = site + "/browse/" + it.Key
			}
			issues = append(issues, &domain.CanonicalIssue{
				ExternalID:   "jira-" + it.Key,
				Title:        it.Fields.Summary,
				Description:  adfToPlainText(it.Fields.Description),
				Status:       it.Fields.Status.Name,
				Priority:     it.Fields.Priority.Name,
				AssigneeID:   assignee,
				ReporterID:   reporter,
				ReporterName: reporterName,
				SourceURL:    link,
				Labels:       it.Fields.Labels,
				Metadata:     map[string]string{"jira_key": it.Key, "self_url": it.Self},
				CreatedAt:    it.Fields.Created.Time,
				UpdatedAt:    it.Fields.Updated.Time,
			})
			if it.Fields.Updated.UTC().Format(time.RFC3339) > newest {
				newest = it.Fields.Updated.UTC().Format(time.RFC3339)
			}
		}

		startAt += len(result.Issues)
		if len(result.Issues) < pageSize || startAt >= result.Total {
			break
		}
		next = strconv.Itoa(startAt)
	}
	checkpoint, hasMore := cur.next(next, newest)

	res := &domain.SyncResult{
		ObjectType:    "issues",
		Issues:        issues,
		NewCheckpoint: checkpoint,
		HasMore:       hasMore,
		ItemsTotal:    len(issues),
	}
	// Resolved/closed is not deleted. Jira reports no deletions to a JQL
	// poll, so a complete listing of every issue key in scope lets the
	// knowledge layer trash deleted (or moved-away) issues — once, on the
	// batch that finishes the listing.
	if !hasMore {
		if ids, complete, err := p.listIssueKeys(ctx); err == nil && complete {
			res.ListingComplete, res.ListedIDs = true, ids
		}
	}
	return res, nil
}

// maxJiraListPages caps the deletion listing (100 keys per page).
const maxJiraListPages = 50

// listIssueKeys lists every issue key in scope (the project, else every
// issue the credential can see). complete is false when the cap was hit.
func (p *JiraProvider) listIssueKeys(ctx context.Context) ([]string, bool, error) {
	jql := "order by key asc"
	if p.projectKey != "" {
		jql = fmt.Sprintf(`project = "%s" order by key asc`, p.projectKey)
	}
	var ids []string
	startAt := 0
	for page := 0; page < maxJiraListPages; page++ {
		q := url.Values{
			"jql":        {jql},
			"startAt":    {fmt.Sprint(startAt)},
			"maxResults": {"100"},
			"fields":     {"updated"},
		}
		var result jiraSearchResult
		if err := p.get(ctx, "/rest/api/3/search?"+q.Encode(), &result); err != nil {
			return nil, false, err
		}
		for _, it := range result.Issues {
			ids = append(ids, "jira-"+it.Key)
		}
		startAt += len(result.Issues)
		if len(result.Issues) == 0 || startAt >= result.Total {
			return ids, true, nil
		}
	}
	return ids, false, nil
}

// browseBase is the site issues are opened on ("https://acme.atlassian.net"),
// "" when unknown.
func (p *JiraProvider) browseBase(ctx context.Context) string {
	if p.siteURL != "" {
		return p.siteURL
	}
	if !strings.Contains(p.baseURL, "api.atlassian.com") {
		p.siteURL = strings.TrimRight(p.baseURL, "/")
		return p.siteURL
	}
	var info struct {
		BaseURL string `json:"baseUrl"`
	}
	if err := p.get(ctx, "/rest/api/3/serverInfo", &info); err == nil {
		p.siteURL = strings.TrimRight(info.BaseURL, "/")
	}
	return p.siteURL
}

// jiraTime parses Jira's timestamps ("2026-01-03T10:00:00.000+0000"), which
// aren't RFC3339 (no colon in the offset).
type jiraTime struct{ time.Time }

func (t *jiraTime) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		return nil
	}
	for _, layout := range []string{"2006-01-02T15:04:05.000-0700", "2006-01-02T15:04:05-0700", time.RFC3339Nano} {
		if v, err := time.Parse(layout, s); err == nil {
			t.Time = v
			return nil
		}
	}
	return fmt.Errorf("jira: unrecognised time %q", s)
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
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return domain.NewHTTPError("jira "+path, resp, body)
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
		// Never report success for something that did not happen.
		return nil, fmt.Errorf("Jira %w", ErrActionNotConnected)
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
