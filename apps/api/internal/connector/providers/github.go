package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

// GitHubProvider syncs repositories, commits, issues, and pull requests from GitHub.
//
// Configuration keys:
//   - "repository": "owner/name" — the repo to sync (required)
//   - "organization": legacy fallback; used as owner if repository has no slash
//
// Credential payload (ConnectorCredential.EncryptedPayload, JSON):
//   - {"token": "<PAT>"}
type GitHubProvider struct {
	baseProvider
	token   string
	owner   string
	repo    string
	apiBase string
	client  *http.Client
}

func NewGitHubProvider() *GitHubProvider {
	return &GitHubProvider{
		apiBase: "https://api.github.com",
		client:  &http.Client{Timeout: 30 * time.Second},
	}
}

func (p *GitHubProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "github",
		DisplayName:      "GitHub",
		Version:          "1.0.0",
		APIVersion:       "2022-11-28",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync GitHub repositories, commits, issues, and pull requests.",
		LogoURL:          "https://github.githubassets.com/images/modules/logos_page/GitHub-Mark.png",
		Scopes:           []string{"repo", "read:org", "read:user"},
		SupportedObjects: []string{"repositories", "issues", "commits", "comments"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 83, RequestsPerDay: 120000, BurstSize: 5},
		Capabilities:     p.Capabilities(),
		Implemented:      true,
	}
}

func (p *GitHubProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsPAT:          true,
		SupportsOAuth:        true,
		SupportsPolling:      true,
		SupportsWebhook:      true,
		SupportsIncremental:  true,
		SupportsDeleteEvents: true,
		IngestKinds:          []string{"documents", "issues"},
		DeletionSync:         true,
	}
}

// Initialize deliberately does not require "repository" to be set: a
// connector created through the OAuth flow (Authorize/Callback) reaches
// Connected with a valid token but no config yet — GitHub's redirect-based
// consent screen has no form to collect which repository mid-flow. The
// requirement is enforced instead in SyncDocuments/SyncIssues, once a sync
// is actually attempted, with an error that says what to do about it.
func (p *GitHubProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if cfg == nil || cfg.Config == nil {
		return nil
	}
	if r, ok := cfg.Config["repository"].(string); ok && r != "" {
		parts := strings.SplitN(r, "/", 2)
		if len(parts) == 2 {
			p.owner, p.repo = parts[0], parts[1]
		} else {
			p.repo = r
		}
	}
	if o, ok := cfg.Config["organization"].(string); ok && o != "" && p.owner == "" {
		p.owner = o
	}
	return nil
}

func (p *GitHubProvider) requireRepository() error {
	if p.owner == "" || p.repo == "" {
		return fmt.Errorf(`github: no repository configured yet — set one via PUT /connectors/{id}/config with {"config":{"repository":"owner/name"}}`)
	}
	return nil
}

// Authenticate reads the PAT from the credential payload: {"token": "..."}.
func (p *GitHubProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	if cred == nil || len(cred.EncryptedPayload) == 0 {
		return fmt.Errorf("github: no credential configured")
	}
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(cred.EncryptedPayload, &payload); err != nil {
		return fmt.Errorf("github: invalid credential payload: %w", err)
	}
	if payload.Token == "" {
		return fmt.Errorf("github: credential payload has no token")
	}
	p.token = payload.Token
	return nil
}

func (p *GitHubProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("github: no token configured")
	}
	var user struct {
		Login string `json:"login"`
	}
	if err := p.get(ctx, "/user", &user); err != nil {
		return fmt.Errorf("github: token validation failed: %w", err)
	}
	return nil
}

// SyncDocuments surfaces the repository README and recent commit history as
// documents. Checkpoint: the repo's pushed_at timestamp — unchanged repos are
// skipped entirely.
func (p *GitHubProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	if err := p.requireRepository(); err != nil {
		return nil, err
	}
	var repoMeta struct {
		FullName    string    `json:"full_name"`
		Description string    `json:"description"`
		HTMLURL     string    `json:"html_url"`
		PushedAt    time.Time `json:"pushed_at"`
		Language    string    `json:"language"`
	}
	if err := p.get(ctx, fmt.Sprintf("/repos/%s/%s", p.owner, p.repo), &repoMeta); err != nil {
		return nil, fmt.Errorf("github: fetch repo: %w", err)
	}

	newCheckpoint := repoMeta.PushedAt.UTC().Format(time.RFC3339)
	if cp.CheckpointValue == newCheckpoint {
		// Nothing pushed since the last sync — incremental no-op.
		return &domain.SyncResult{ObjectType: "documents", NewCheckpoint: newCheckpoint, ItemsSkipped: 1}, nil
	}

	var docs []*domain.CanonicalDocument

	// README (raw). A README removed from the repository is a deletion.
	var deleted []string
	readmeID := fmt.Sprintf("github-readme-%s-%s", p.owner, p.repo)
	readme, err := p.getRaw(ctx, fmt.Sprintf("/repos/%s/%s/readme", p.owner, p.repo))
	if errors.Is(err, errGitHubNotFound) {
		deleted = append(deleted, readmeID)
	}
	if err == nil && len(readme) > 0 {
		docs = append(docs, &domain.CanonicalDocument{
			ExternalID:  readmeID,
			Title:       fmt.Sprintf("%s — README", repoMeta.FullName),
			Content:     string(readme),
			ContentType: "text/markdown",
			Size:        int64(len(readme)),
			SourceURL:   repoMeta.HTMLURL,
			Tags:        []string{"github", "readme"},
			Metadata:    map[string]string{"repository": repoMeta.FullName, "language": repoMeta.Language},
			UpdatedAt:   repoMeta.PushedAt,
		})
	}

	// Recent commit history as a digest document (since checkpoint when set)
	q := url.Values{"per_page": {"30"}}
	if cp.CheckpointValue != "" {
		q.Set("since", cp.CheckpointValue)
	}
	var commits []struct {
		SHA    string `json:"sha"`
		Commit struct {
			Message string `json:"message"`
			Author  struct {
				Name string    `json:"name"`
				Date time.Time `json:"date"`
			} `json:"author"`
		} `json:"commit"`
	}
	if err := p.get(ctx, fmt.Sprintf("/repos/%s/%s/commits?%s", p.owner, p.repo, q.Encode()), &commits); err == nil && len(commits) > 0 {
		var b strings.Builder
		fmt.Fprintf(&b, "Commit history for %s (%d commits)\n\n", repoMeta.FullName, len(commits))
		var authors []string
		seenAuthor := map[string]bool{}
		for _, c := range commits {
			if n := c.Commit.Author.Name; n != "" && !seenAuthor[n] {
				seenAuthor[n] = true
				authors = append(authors, n)
			}
			fmt.Fprintf(&b, "- %s (%s, %s): %s\n",
				shortSHA(c.SHA), c.Commit.Author.Name,
				c.Commit.Author.Date.Format("2006-01-02"),
				strings.SplitN(c.Commit.Message, "\n", 2)[0])
		}
		docs = append(docs, &domain.CanonicalDocument{
			ExternalID:  fmt.Sprintf("github-commits-%s-%s-%s", p.owner, p.repo, newCheckpoint),
			Title:       fmt.Sprintf("%s — commit digest %s", repoMeta.FullName, time.Now().UTC().Format("2006-01-02")),
			Content:     b.String(),
			ContentType: "text/markdown",
			Size:        int64(b.Len()),
			SourceURL:   repoMeta.HTMLURL + "/commits",
			Author:      strings.Join(authors, ", "),
			Tags:        []string{"github", "commits"},
			Metadata:    map[string]string{"repository": repoMeta.FullName},
			UpdatedAt:   time.Now().UTC(),
		})
	}

	return &domain.SyncResult{
		ObjectType:    "documents",
		Documents:     docs,
		NewCheckpoint: newCheckpoint,
		ItemsTotal:    len(docs),
		Deleted:       deleted,
	}, nil
}

// SyncIssues pulls issues updated since the checkpoint (RFC3339). Pull
// requests appear on the issues API too and are filtered out.
func (p *GitHubProvider) SyncIssues(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	if err := p.requireRepository(); err != nil {
		return nil, err
	}
	if lc, ok := parseListCursor(cp.CheckpointValue); ok {
		return p.continueIssueListing(ctx, lc)
	}
	q := url.Values{"state": {"all"}, "per_page": {"50"}, "sort": {"updated"}, "direction": {"desc"}}
	if cp.CheckpointValue != "" {
		q.Set("since", cp.CheckpointValue)
	}
	var raw []struct {
		Number    int       `json:"number"`
		Title     string    `json:"title"`
		Body      string    `json:"body"`
		State     string    `json:"state"`
		HTMLURL   string    `json:"html_url"`
		CreatedAt time.Time `json:"created_at"`
		UpdatedAt time.Time `json:"updated_at"`
		User      struct {
			Login string `json:"login"`
		} `json:"user"`
		PullRequest *struct{} `json:"pull_request,omitempty"`
	}
	if err := p.get(ctx, fmt.Sprintf("/repos/%s/%s/issues?%s", p.owner, p.repo, q.Encode()), &raw); err != nil {
		return nil, fmt.Errorf("github: fetch issues: %w", err)
	}

	var issues []*domain.CanonicalIssue
	for _, it := range raw {
		if it.PullRequest != nil {
			continue // PRs ride the issues API; skip them here
		}
		issues = append(issues, &domain.CanonicalIssue{
			ExternalID:   p.issueID(it.Number),
			Title:        it.Title,
			Description:  it.Body,
			Status:       it.State,
			ReporterID:   it.User.Login,
			ReporterName: it.User.Login,
			SourceURL:    it.HTMLURL,
			CreatedAt:    it.CreatedAt,
			UpdatedAt:    it.UpdatedAt,
		})
	}

	// Filtered PRs are not "skipped items" — reporting them as skipped makes
	// the engine's processed counter go negative.
	res := &domain.SyncResult{
		ObjectType:    "issues",
		Issues:        issues,
		NewCheckpoint: time.Now().UTC().Format(time.RFC3339),
		ItemsTotal:    len(issues),
	}
	// Closed is not deleted (closed issues stay knowledge). Deleted issues
	// vanish from the API, so a complete listing of every issue number lets
	// the knowledge layer trash them. A repository with more issues than one
	// batch can enumerate carries the listing into the next batch rather than
	// discarding the ids gathered so far.
	base := res.NewCheckpoint
	ids, next, err := p.listIssueIDs(ctx, 0, nil)
	if err != nil {
		// Never reconcile on a partial listing; just make the gap visible.
		res.ListingTruncated = true
		return res, nil
	}
	if next == 0 {
		res.ListingComplete, res.ListedIDs = true, ids
		return res, nil
	}
	res.HasMore = true
	res.NewCheckpoint = encodeListCursor(listCursor{Base: base, Next: strconv.Itoa(next), IDs: ids})
	return res, nil
}

// continueIssueListing resumes an issue listing whose pages outran a single
// batch. Content is skipped while it runs; Base restores the content
// checkpoint when the listing finishes.
func (p *GitHubProvider) continueIssueListing(ctx context.Context, lc *listCursor) (*domain.SyncResult, error) {
	start, _ := strconv.Atoi(lc.Next)
	ids, next, err := p.listIssueIDs(ctx, start, lc.IDs)
	if err != nil {
		return nil, fmt.Errorf("github: list issues: %w", err)
	}
	nextStr := ""
	if next != 0 {
		nextStr = strconv.Itoa(next)
	}
	return listingBatch("issues", lc.Base, nextStr, ids), nil
}

func (p *GitHubProvider) issueID(number int) string {
	return fmt.Sprintf("github-issue-%s-%s-%d", p.owner, p.repo, number)
}

// maxGitHubIssueListPages caps the deletion listing (100 issues per page).
const maxGitHubIssueListPages = 30

// listIssueIDs appends up to maxGitHubIssueListPages pages of issue ids
// (open and closed, PRs excluded) to ids, starting at 0-based page start.
// next == 0 means the listing is complete; otherwise it is the page the next
// batch resumes from, so a repository larger than one batch still reconciles.
func (p *GitHubProvider) listIssueIDs(ctx context.Context, startPage int, ids []string) ([]string, int, error) {
	for page := startPage; page < startPage+maxGitHubIssueListPages; page++ {
		q := url.Values{"state": {"all"}, "per_page": {"100"}, "page": {fmt.Sprint(page + 1)}}
		var raw []struct {
			Number      int       `json:"number"`
			PullRequest *struct{} `json:"pull_request,omitempty"`
		}
		if err := p.get(ctx, fmt.Sprintf("/repos/%s/%s/issues?%s", p.owner, p.repo, q.Encode()), &raw); err != nil {
			return nil, 0, err
		}
		for _, it := range raw {
			if it.PullRequest == nil {
				ids = append(ids, p.issueID(it.Number))
			}
		}
		if len(raw) < 100 {
			return ids, 0, nil
		}
	}
	return ids, startPage + maxGitHubIssueListPages, nil
}

// ─── HTTP helpers ─────────────────────────────────────────────────────────────

func (p *GitHubProvider) get(ctx context.Context, path string, out interface{}) error {
	body, err := p.do(ctx, path, "application/vnd.github+json")
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

func (p *GitHubProvider) getRaw(ctx context.Context, path string) ([]byte, error) {
	return p.do(ctx, path, "application/vnd.github.raw+json")
}

func (p *GitHubProvider) do(ctx context.Context, path, accept string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.apiBase+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20)) // 10 MB cap
	if err != nil {
		return nil, err
	}
	if (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests) &&
		(resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != "") {
		return nil, &domain.RateLimitedError{Op: "github " + path, RetryAfter: githubRetryAfter(resp.Header, time.Now())}
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("github: %s: %w (%w)", path, errGitHubNotFound, domain.NewHTTPError("github "+path, resp, body))
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("github: %w", domain.NewHTTPError(path, resp, body))
	}
	return body, nil
}

// githubRetryAfter reads GitHub's Retry-After (secondary limits) or
// X-RateLimit-Reset (primary limit, epoch seconds).
func githubRetryAfter(h http.Header, now time.Time) time.Duration {
	if d := domain.ParseRetryAfter(h.Get("Retry-After"), now); d > 0 {
		return d
	}
	if reset, err := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64); err == nil {
		if d := time.Unix(reset, 0).Sub(now); d > 0 {
			return d + time.Second
		}
	}
	return time.Minute
}

// WebhookProvider / WebhookRouteKeys route GitHub webhook deliveries to this
// connection by its repository.
func (p *GitHubProvider) WebhookProvider() string { return "github" }

func (p *GitHubProvider) WebhookRouteKeys() []string {
	if p.owner == "" || p.repo == "" {
		return nil
	}
	return []string{"repo:" + strings.ToLower(p.owner+"/"+p.repo)}
}

// SupportsAction reports whether GitHub provider can perform the named action.
func (p *GitHubProvider) SupportsAction(action string) bool {
	return action == "github_issue_create"
}

// ExecuteAction handles GitHub write-back actions (e.g. creating issues).
func (p *GitHubProvider) ExecuteAction(ctx context.Context, workspaceID, actorID uuid.UUID, action string, payload json.RawMessage) (json.RawMessage, error) {
	if action != "github_issue_create" {
		return nil, fmt.Errorf("github: unsupported action %q", action)
	}
	var pl struct {
		Title  string   `json:"title"`
		Body   string   `json:"body"`
		Repo   string   `json:"repo,omitempty"`
		Owner  string   `json:"owner,omitempty"`
		Labels []string `json:"labels,omitempty"`
	}
	if err := json.Unmarshal(payload, &pl); err != nil {
		return nil, fmt.Errorf("github: invalid payload: %w", err)
	}
	if pl.Title == "" {
		return nil, fmt.Errorf("github: title required")
	}

	owner := p.owner
	if pl.Owner != "" {
		owner = pl.Owner
	}
	repo := p.repo
	if pl.Repo != "" {
		repo = pl.Repo
	}

	if p.token == "" || owner == "" || repo == "" {
		// Never report success for something that did not happen.
		return nil, fmt.Errorf("GitHub %w", ErrActionNotConnected)
	}

	bodyMap := map[string]any{
		"title": pl.Title,
		"body":  pl.Body,
	}
	if len(pl.Labels) > 0 {
		bodyMap["labels"] = pl.Labels
	}
	b, _ := json.Marshal(bodyMap)
	path := fmt.Sprintf("/repos/%s/%s/issues", owner, repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.apiBase+path, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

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
		return nil, fmt.Errorf("github: api error status %d: %s", resp.StatusCode, string(respBytes))
	}
	return json.RawMessage(respBytes), nil
}

// errGitHubNotFound: the API answered 404 (the object does not exist).
var errGitHubNotFound = errors.New("not found (404)")

// shortSHA abbreviates a commit SHA the way git does, tolerating short ones.
func shortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}
