package services

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// GitHub pages are an application shell: capturing the HTML of a repository,
// a file or a gist yields the navigation chrome and none of the content. The
// API and raw.githubusercontent.com serve the content itself, so these links
// are read from there.
const (
	githubAPIBase = "https://api.github.com"
	githubRawBase = "https://raw.githubusercontent.com"

	// ghMaxTreePaths bounds the file listing placed in the capture.
	ghMaxTreePaths = 400
	// ghMaxFiles and ghMaxFileBytes bound how many extra documentation files
	// a repository capture reads, and how much of each.
	ghMaxFiles     = 8
	ghMaxFileBytes = 40 << 10
	// ghMaxTotalBytes bounds the whole capture.
	ghMaxTotalBytes = 400 << 10
	ghMaxComments   = 50
)

type ghKind int

const (
	ghRepo ghKind = iota
	ghTree
	ghBlob
	ghIssue
	ghGist
)

type ghTarget struct {
	kind   ghKind
	owner  string
	repo   string
	ref    string // branch, tag or commit; empty for the default branch
	path   string
	number string // issue or pull request number
	gistID string
}

// parseGitHubURL recognises the public GitHub pages whose content is worth
// reading through the API. Anything else on github.com (the marketplace, a
// user's profile, a search) is left to the ordinary page reader.
func parseGitHubURL(u *url.URL) (ghTarget, bool) {
	host := strings.ToLower(u.Hostname())
	parts := strings.FieldsFunc(u.Path, func(r rune) bool { return r == '/' })

	if host == "gist.github.com" {
		// /{user}/{id} or /{id}
		if len(parts) == 0 {
			return ghTarget{}, false
		}
		id := parts[len(parts)-1]
		if len(parts) > 2 || !isHexish(id) {
			return ghTarget{}, false
		}
		return ghTarget{kind: ghGist, gistID: id}, true
	}
	if host != "github.com" && host != "www.github.com" {
		return ghTarget{}, false
	}
	if len(parts) < 2 || reservedGitHubOwner[strings.ToLower(parts[0])] {
		return ghTarget{}, false
	}
	t := ghTarget{owner: parts[0], repo: strings.TrimSuffix(parts[1], ".git")}
	if len(parts) == 2 {
		t.kind = ghRepo
		return t, true
	}
	switch parts[2] {
	case "tree":
		t.kind = ghTree
		if len(parts) >= 4 {
			t.ref = parts[3]
			t.path = strings.Join(parts[4:], "/")
		}
		return t, true
	case "blob", "raw":
		if len(parts) < 5 {
			return ghTarget{}, false
		}
		t.kind, t.ref, t.path = ghBlob, parts[3], strings.Join(parts[4:], "/")
		return t, true
	case "issues", "pull":
		if len(parts) < 4 || !allDigits(parts[3]) {
			return ghTarget{}, false
		}
		t.kind, t.number = ghIssue, parts[3]
		return t, true
	}
	return ghTarget{}, false
}

var reservedGitHubOwner = map[string]bool{
	"features": true, "marketplace": true, "pricing": true, "login": true, "signup": true,
	"settings": true, "orgs": true, "topics": true, "collections": true, "sponsors": true,
	"search": true, "explore": true, "about": true, "enterprise": true, "apps": true,
	"notifications": true, "issues": true, "pulls": true, "readme": true, "security": true,
}

func isGitHubLink(u *url.URL) bool {
	_, ok := parseGitHubURL(u)
	return ok
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func isHexish(s string) bool {
	if len(s) < 8 {
		return false
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}

func (s *CaptureService) ghAPI() string {
	if s.githubAPI != "" {
		return s.githubAPI
	}
	return githubAPIBase
}

func (s *CaptureService) ghRaw() string {
	if s.githubRaw != "" {
		return s.githubRaw
	}
	return githubRawBase
}

// ghGet fetches one GitHub URL. accept selects the representation. A
// GITHUB_TOKEN in the environment lifts the anonymous 60-requests-an-hour
// limit; it is only ever sent to the API host.
func (s *CaptureService) ghGet(ctx context.Context, target, accept string, limit int64) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, 0, err
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	req.Header.Set("User-Agent", "breno-capture")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if tok := os.Getenv("GITHUB_TOKEN"); tok != "" && strings.HasPrefix(target, s.ghAPI()) {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := s.client(20 * time.Second).Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	// A file larger than the limit is read up to the limit: the start of a long
	// README or source file is worth having, unlike a half-read page.
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return body, resp.StatusCode, nil
}

func ghError(what string, status int) error {
	switch status {
	case http.StatusNotFound:
		return fmt.Errorf("%s was not found, or it is private", what)
	case http.StatusForbidden, http.StatusTooManyRequests:
		return fmt.Errorf("GitHub is limiting requests right now; try again later (reading %s)", what)
	}
	return fmt.Errorf("GitHub answered %d for %s", status, what)
}

// fetchGitHub reads a GitHub link and returns its text and a title.
func (s *CaptureService) fetchGitHub(ctx context.Context, t ghTarget) (text, title string, err error) {
	switch t.kind {
	case ghGist:
		return s.fetchGist(ctx, t)
	case ghBlob:
		return s.fetchGitHubFile(ctx, t)
	case ghIssue:
		return s.fetchGitHubIssue(ctx, t)
	default:
		return s.fetchGitHubRepo(ctx, t)
	}
}

type ghRepoInfo struct {
	FullName      string   `json:"full_name"`
	Description   string   `json:"description"`
	DefaultBranch string   `json:"default_branch"`
	Language      string   `json:"language"`
	Topics        []string `json:"topics"`
	Stars         int      `json:"stargazers_count"`
	License       *struct {
		Name string `json:"name"`
	} `json:"license"`
	Homepage string `json:"homepage"`
}

func (s *CaptureService) fetchGitHubRepo(ctx context.Context, t ghTarget) (string, string, error) {
	repoPath := t.owner + "/" + t.repo
	body, status, err := s.ghGet(ctx, fmt.Sprintf("%s/repos/%s", s.ghAPI(), repoPath), "application/vnd.github+json", 1<<20)
	if err != nil {
		return "", "", fmt.Errorf("reading the repository: %w", err)
	}
	if status != http.StatusOK {
		return "", "", ghError("the repository "+repoPath, status)
	}
	var info ghRepoInfo
	if err := json.Unmarshal(body, &info); err != nil {
		return "", "", fmt.Errorf("reading the repository: %w", err)
	}
	ref := t.ref
	if ref == "" {
		ref = info.DefaultBranch
	}

	var sb strings.Builder
	title := "GitHub: " + info.FullName
	if info.Description != "" {
		title += " — " + info.Description
	}
	fmt.Fprintf(&sb, "# %s\n\n", info.FullName)
	if info.Description != "" {
		fmt.Fprintf(&sb, "%s\n\n", info.Description)
	}
	meta := []string{}
	if info.Language != "" {
		meta = append(meta, "Main language: "+info.Language)
	}
	if info.License != nil && info.License.Name != "" {
		meta = append(meta, "License: "+info.License.Name)
	}
	if len(info.Topics) > 0 {
		meta = append(meta, "Topics: "+strings.Join(info.Topics, ", "))
	}
	if info.Homepage != "" {
		meta = append(meta, "Homepage: "+info.Homepage)
	}
	meta = append(meta, fmt.Sprintf("Stars: %d", info.Stars), "Branch: "+ref)
	sb.WriteString(strings.Join(meta, "\n") + "\n\n")

	// README: for a folder link, that folder's README; otherwise the root one.
	readmeURL := fmt.Sprintf("%s/repos/%s/readme?ref=%s", s.ghAPI(), repoPath, url.QueryEscape(ref))
	if t.path != "" {
		readmeURL = fmt.Sprintf("%s/repos/%s/readme/%s?ref=%s", s.ghAPI(), repoPath, escapePath(t.path), url.QueryEscape(ref))
	}
	if b, st, err := s.ghGet(ctx, readmeURL, "application/vnd.github.raw+json", ghMaxFileBytes*4); err == nil && st == http.StatusOK && utf8.Valid(b) {
		fmt.Fprintf(&sb, "## README\n\n%s\n\n", strings.TrimSpace(string(b)))
	}

	// The file listing gives the shape of the project.
	paths := s.ghTreePaths(ctx, repoPath, ref, t.path)
	if len(paths) > 0 {
		sb.WriteString("## Files\n\n")
		for i, p := range paths {
			if i >= ghMaxTreePaths {
				fmt.Fprintf(&sb, "… and %d more\n", len(paths)-ghMaxTreePaths)
				break
			}
			sb.WriteString(p + "\n")
		}
		sb.WriteString("\n")
	}

	// A handful of the documentation and manifest files say what the project
	// is and how it is built.
	read := 0
	for _, p := range pickKeyFiles(paths) {
		if read >= ghMaxFiles || sb.Len() > ghMaxTotalBytes {
			break
		}
		b, st, err := s.ghGet(ctx, fmt.Sprintf("%s/%s/%s/%s", s.ghRaw(), repoPath, url.PathEscape(ref), escapePath(p)), "", ghMaxFileBytes)
		if err != nil || st != http.StatusOK || !utf8.Valid(b) || len(strings.TrimSpace(string(b))) == 0 {
			continue
		}
		fmt.Fprintf(&sb, "## %s\n\n%s\n\n", p, strings.TrimSpace(string(b)))
		read++
	}
	return strings.TrimSpace(sb.String()), title, nil
}

// ghTreePaths lists the blob paths of a ref, restricted to a folder when one
// is given.
func (s *CaptureService) ghTreePaths(ctx context.Context, repoPath, ref, folder string) []string {
	body, status, err := s.ghGet(ctx, fmt.Sprintf("%s/repos/%s/git/trees/%s?recursive=1", s.ghAPI(), repoPath, url.PathEscape(ref)), "application/vnd.github+json", 8<<20)
	if err != nil || status != http.StatusOK {
		return nil
	}
	var tree struct {
		Tree []struct {
			Path string `json:"path"`
			Type string `json:"type"`
		} `json:"tree"`
	}
	if json.Unmarshal(body, &tree) != nil {
		return nil
	}
	prefix := ""
	if folder != "" {
		prefix = strings.TrimSuffix(folder, "/") + "/"
	}
	var out []string
	for _, e := range tree.Tree {
		if e.Type != "blob" || !strings.HasPrefix(e.Path, prefix) {
			continue
		}
		out = append(out, e.Path)
	}
	sort.Strings(out)
	return out
}

// pickKeyFiles chooses which files, beyond the README, to read: top-level
// documentation, build manifests and the docs folder, shallowest first.
func pickKeyFiles(paths []string) []string {
	score := func(p string) int {
		base := strings.ToLower(path.Base(p))
		depth := strings.Count(p, "/")
		ext := strings.ToLower(path.Ext(p))
		switch {
		case strings.HasPrefix(strings.ToLower(base), "readme"):
			return -1 // already read
		case depth == 0 && (strings.HasPrefix(base, "contributing") || strings.HasPrefix(base, "architecture") || strings.HasPrefix(base, "changelog") || strings.HasPrefix(base, "security")):
			return 1
		case depth == 0 && (base == "package.json" || base == "go.mod" || base == "pyproject.toml" || base == "cargo.toml" || base == "pom.xml" || base == "requirements.txt" || base == "composer.json" || base == "gemfile" || base == "build.gradle"):
			return 2
		case (strings.HasPrefix(p, "docs/") || strings.HasPrefix(p, "doc/")) && (ext == ".md" || ext == ".rst" || ext == ".txt"):
			return 3 + depth
		case depth == 0 && (ext == ".md" || ext == ".rst"):
			return 4
		}
		return -1
	}
	type sc struct {
		p string
		s int
	}
	var picked []sc
	for _, p := range paths {
		if v := score(p); v > 0 {
			picked = append(picked, sc{p, v})
		}
	}
	sort.SliceStable(picked, func(i, j int) bool { return picked[i].s < picked[j].s })
	out := make([]string, 0, len(picked))
	for _, x := range picked {
		out = append(out, x.p)
	}
	return out
}

func escapePath(p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.Join(segs, "/")
}

func (s *CaptureService) fetchGitHubFile(ctx context.Context, t ghTarget) (string, string, error) {
	rawURL := fmt.Sprintf("%s/%s/%s/%s/%s", s.ghRaw(), t.owner, t.repo, url.PathEscape(t.ref), escapePath(t.path))
	body, status, err := s.ghGet(ctx, rawURL, "", ghMaxTotalBytes)
	if err != nil {
		return "", "", fmt.Errorf("reading the file: %w", err)
	}
	if status != http.StatusOK {
		return "", "", ghError("the file "+t.path, status)
	}
	if !utf8.Valid(body) {
		return "", "", fmt.Errorf("%s is a binary file, so there is no text to read", t.path)
	}
	title := fmt.Sprintf("%s/%s: %s", t.owner, t.repo, t.path)
	return fmt.Sprintf("# %s\n\nFile %s in %s/%s (%s)\n\n%s", t.path, t.path, t.owner, t.repo, t.ref, string(body)), title, nil
}

func (s *CaptureService) fetchGitHubIssue(ctx context.Context, t ghTarget) (string, string, error) {
	base := fmt.Sprintf("%s/repos/%s/%s/issues/%s", s.ghAPI(), t.owner, t.repo, t.number)
	body, status, err := s.ghGet(ctx, base, "application/vnd.github+json", 2<<20)
	if err != nil {
		return "", "", fmt.Errorf("reading the issue: %w", err)
	}
	if status != http.StatusOK {
		return "", "", ghError(fmt.Sprintf("issue %s#%s", t.owner+"/"+t.repo, t.number), status)
	}
	var issue struct {
		Title string `json:"title"`
		Body  string `json:"body"`
		State string `json:"state"`
		User  struct {
			Login string `json:"login"`
		} `json:"user"`
		Labels []struct {
			Name string `json:"name"`
		} `json:"labels"`
		PullRequest *struct{} `json:"pull_request"`
	}
	if err := json.Unmarshal(body, &issue); err != nil {
		return "", "", fmt.Errorf("reading the issue: %w", err)
	}
	kind := "Issue"
	if issue.PullRequest != nil {
		kind = "Pull request"
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "# %s #%s: %s\n\nState: %s. Opened by %s.\n", kind, t.number, issue.Title, issue.State, issue.User.Login)
	if len(issue.Labels) > 0 {
		names := make([]string, len(issue.Labels))
		for i, l := range issue.Labels {
			names[i] = l.Name
		}
		fmt.Fprintf(&sb, "Labels: %s\n", strings.Join(names, ", "))
	}
	fmt.Fprintf(&sb, "\n%s\n", issue.Body)
	if cb, st, err := s.ghGet(ctx, base+fmt.Sprintf("/comments?per_page=%d", ghMaxComments), "application/vnd.github+json", 2<<20); err == nil && st == http.StatusOK {
		var comments []struct {
			Body string `json:"body"`
			User struct {
				Login string `json:"login"`
			} `json:"user"`
		}
		if json.Unmarshal(cb, &comments) == nil {
			for _, c := range comments {
				fmt.Fprintf(&sb, "\n---\n%s commented:\n\n%s\n", c.User.Login, c.Body)
			}
		}
	}
	return strings.TrimSpace(sb.String()), fmt.Sprintf("%s/%s %s #%s: %s", t.owner, t.repo, kind, t.number, issue.Title), nil
}

func (s *CaptureService) fetchGist(ctx context.Context, t ghTarget) (string, string, error) {
	body, status, err := s.ghGet(ctx, fmt.Sprintf("%s/gists/%s", s.ghAPI(), t.gistID), "application/vnd.github+json", 4<<20)
	if err != nil {
		return "", "", fmt.Errorf("reading the gist: %w", err)
	}
	if status != http.StatusOK {
		return "", "", ghError("the gist", status)
	}
	var g struct {
		Description string `json:"description"`
		Owner       struct {
			Login string `json:"login"`
		} `json:"owner"`
		Files map[string]struct {
			Filename  string `json:"filename"`
			Content   string `json:"content"`
			Truncated bool   `json:"truncated"`
			RawURL    string `json:"raw_url"`
		} `json:"files"`
	}
	if err := json.Unmarshal(body, &g); err != nil {
		return "", "", fmt.Errorf("reading the gist: %w", err)
	}
	names := make([]string, 0, len(g.Files))
	for n := range g.Files {
		names = append(names, n)
	}
	sort.Strings(names)
	var sb strings.Builder
	title := "Gist: " + g.Description
	if g.Description == "" && len(names) > 0 {
		title = "Gist: " + names[0]
	}
	if g.Description != "" {
		fmt.Fprintf(&sb, "# %s\n\n", g.Description)
	}
	if g.Owner.Login != "" {
		fmt.Fprintf(&sb, "By %s\n\n", g.Owner.Login)
	}
	for _, n := range names {
		f := g.Files[n]
		content := f.Content
		if f.Truncated && f.RawURL != "" {
			if b, st, err := s.ghGet(ctx, f.RawURL, "", ghMaxTotalBytes); err == nil && st == http.StatusOK {
				content = string(b)
			}
		}
		fmt.Fprintf(&sb, "## %s\n\n%s\n\n", f.Filename, content)
	}
	return strings.TrimSpace(sb.String()), title, nil
}
