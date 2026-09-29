package actions

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"company-brain/api/internal/connector/nango"

	"github.com/google/uuid"
)

// NangoConnections finds a workspace's live Nango connection for one of
// providers (integrations.Repository).
type NangoConnections interface {
	FindUsable(ctx context.Context, orgID uuid.UUID, providers []string) (connectionID, integration, provider string, ok bool, err error)
}

// NangoProxy is the Nango client as actions use it.
type NangoProxy interface {
	Proxy(ctx context.Context, method, path string, query url.Values, body any, connectionID, integration string) (*nango.ProxyResponse, error)
	GetConnection(ctx context.Context, connectionID, integration string) (*nango.Connection, error)
}

// SetNango lets actions execute through a workspace's Nango connection
// (ADR-015). The native path remains for workspaces without one.
func (s *Service) SetNango(conns NangoConnections, proxy NangoProxy) {
	s.nangoConns, s.nangoProxy = conns, proxy
}

// nangoProviders maps an action connector key to the Nango providers that
// can execute it (e.g. GitHub via OAuth app, GitHub App or a token).
var nangoProviders = map[string][]string{
	"slack":    {"slack"},
	"gmail":    {"google-mail"},
	"email":    {"google-mail"},
	"calendar": {"google-calendar"},
	"github":   {"github-app-oauth", "github", "github-app", "github-pat"},
	"jira":     {"jira"},
}

// nangoExecutorFor returns an executor bound to the workspace's Nango
// connection for connectorKey, or nil when there isn't one.
func (s *Service) nangoExecutorFor(ctx context.Context, workspaceID uuid.UUID, connectorKey string) (ActionExecutor, error) {
	providers, ok := nangoProviders[connectorKey]
	if !ok || s.nangoConns == nil || s.nangoProxy == nil {
		return nil, nil
	}
	connID, integration, provider, found, err := s.nangoConns.FindUsable(ctx, workspaceID, providers)
	if err != nil || !found {
		return nil, err
	}
	return &nangoExecutor{proxy: s.nangoProxy, connectionID: connID, integration: integration, provider: provider, connectorKey: connectorKey}, nil
}

// nangoExecutor turns a governed action into one authenticated provider call
// through Nango's proxy. Payloads are the same as the native executors'.
type nangoExecutor struct {
	proxy        NangoProxy
	connectionID string
	integration  string
	provider     string
	connectorKey string
}

func (e *nangoExecutor) SupportsAction(action string) bool {
	switch e.connectorKey {
	case "slack":
		return action == "slack_post"
	case "gmail", "email":
		return action == "email_send"
	case "calendar":
		return action == "calendar_create"
	case "github":
		return action == "github_issue_create"
	case "jira":
		return action == "jira_issue_create"
	}
	return false
}

func (e *nangoExecutor) call(ctx context.Context, method, path string, body any) (map[string]any, error) {
	res, err := e.proxy.Proxy(ctx, method, path, nil, body, e.connectionID, e.integration)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	_ = json.Unmarshal(res.Body, &out)
	if res.Status < 200 || res.Status > 299 {
		return nil, fmt.Errorf("%s returned %d: %s", e.provider, res.Status, providerMessage(out, res.Body))
	}
	return out, nil
}

// providerMessage extracts a human-readable error without echoing secrets.
func providerMessage(out map[string]any, raw []byte) string {
	for _, k := range []string{"message", "error_description", "error", "errorMessages"} {
		switch v := out[k].(type) {
		case string:
			return v
		case []any:
			if len(v) > 0 {
				return fmt.Sprint(v[0])
			}
		case map[string]any:
			if m, ok := v["message"].(string); ok {
				return m
			}
		}
	}
	s := strings.TrimSpace(string(raw))
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

func (e *nangoExecutor) ExecuteAction(ctx context.Context, _, _ uuid.UUID, action string, payload json.RawMessage) (json.RawMessage, error) {
	switch action {
	case "slack_post":
		var pl struct {
			Channel string `json:"channel"`
			Text    string `json:"text"`
		}
		if err := json.Unmarshal(payload, &pl); err != nil || pl.Text == "" {
			return nil, fmt.Errorf("slack: text required")
		}
		if pl.Channel == "" {
			pl.Channel = "#general"
		}
		out, err := e.call(ctx, http.MethodPost, "/chat.postMessage", map[string]string{"channel": pl.Channel, "text": pl.Text})
		if err != nil {
			return nil, err
		}
		// Slack answers 200 with ok:false for failures.
		if ok, _ := out["ok"].(bool); !ok {
			return nil, fmt.Errorf("slack: %v", out["error"])
		}
		return json.Marshal(map[string]any{"ok": true, "channel": out["channel"], "ts": out["ts"]})

	case "email_send":
		var pl struct {
			To      string   `json:"to"`
			Subject string   `json:"subject"`
			Body    string   `json:"body"`
			CC      []string `json:"cc,omitempty"`
		}
		if err := json.Unmarshal(payload, &pl); err != nil || pl.To == "" || pl.Subject == "" {
			return nil, fmt.Errorf("gmail: to and subject required")
		}
		out, err := e.call(ctx, http.MethodPost, "/gmail/v1/users/me/messages/send", map[string]string{"raw": rfc822(pl.To, pl.CC, pl.Subject, pl.Body)})
		if err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"ok": true, "message_id": out["id"], "thread_id": out["threadId"]})

	case "calendar_create":
		var pl struct {
			Summary     string   `json:"summary"`
			Description string   `json:"description"`
			StartTime   string   `json:"start_time"`
			EndTime     string   `json:"end_time"`
			Attendees   []string `json:"attendees"`
		}
		if err := json.Unmarshal(payload, &pl); err != nil || pl.Summary == "" || pl.StartTime == "" || pl.EndTime == "" {
			return nil, fmt.Errorf("google_calendar: summary, start_time and end_time required")
		}
		event := map[string]any{
			"summary": pl.Summary, "description": pl.Description,
			"start": map[string]string{"dateTime": pl.StartTime}, "end": map[string]string{"dateTime": pl.EndTime},
		}
		if len(pl.Attendees) > 0 {
			var att []map[string]string
			for _, a := range pl.Attendees {
				att = append(att, map[string]string{"email": a})
			}
			event["attendees"] = att
		}
		out, err := e.call(ctx, http.MethodPost, "/calendar/v3/calendars/primary/events", event)
		if err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"ok": true, "event_id": out["id"], "html_link": out["htmlLink"]})

	case "github_issue_create":
		var pl struct {
			Title  string   `json:"title"`
			Body   string   `json:"body"`
			Repo   string   `json:"repo,omitempty"`
			Owner  string   `json:"owner,omitempty"`
			Labels []string `json:"labels,omitempty"`
		}
		if err := json.Unmarshal(payload, &pl); err != nil || pl.Title == "" {
			return nil, fmt.Errorf("github: title required")
		}
		if pl.Owner == "" || pl.Repo == "" {
			return nil, fmt.Errorf("github: owner and repo required")
		}
		issue := map[string]any{"title": pl.Title, "body": pl.Body}
		if len(pl.Labels) > 0 {
			issue["labels"] = pl.Labels
		}
		out, err := e.call(ctx, http.MethodPost, "/repos/"+url.PathEscape(pl.Owner)+"/"+url.PathEscape(pl.Repo)+"/issues", issue)
		if err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"ok": true, "issue_number": out["number"], "html_url": out["html_url"]})

	case "jira_issue_create":
		var pl struct {
			Summary     string `json:"summary"`
			Description string `json:"description"`
			ProjectKey  string `json:"project_key,omitempty"`
			IssueType   string `json:"issue_type,omitempty"`
		}
		if err := json.Unmarshal(payload, &pl); err != nil || pl.Summary == "" {
			return nil, fmt.Errorf("jira: summary required")
		}
		if pl.ProjectKey == "" {
			return nil, fmt.Errorf("jira: project_key required")
		}
		if pl.IssueType == "" {
			pl.IssueType = "Task"
		}
		conn, err := e.proxy.GetConnection(ctx, e.connectionID, e.integration)
		if err != nil {
			return nil, err
		}
		cloudID, _ := conn.ConnectionConfig["cloudId"].(string)
		if cloudID == "" {
			return nil, fmt.Errorf("jira: the connection has no Atlassian site; reconnect Jira")
		}
		fields := map[string]any{
			"project": map[string]string{"key": pl.ProjectKey}, "summary": pl.Summary,
			"issuetype": map[string]string{"name": pl.IssueType}, "description": adf(pl.Description),
		}
		out, err := e.call(ctx, http.MethodPost, "/ex/jira/"+url.PathEscape(cloudID)+"/rest/api/3/issue", map[string]any{"fields": fields})
		if err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"ok": true, "issue_key": out["key"], "self": out["self"]})
	}
	return nil, fmt.Errorf("action %q is not supported through %s", action, e.provider)
}

// rfc822 builds a minimal plain-text message, base64url-encoded for Gmail.
func rfc822(to string, cc []string, subject, body string) string {
	clean := func(s string) string { return strings.NewReplacer("\r", " ", "\n", " ").Replace(s) }
	var b strings.Builder
	b.WriteString("To: " + clean(to) + "\r\n")
	if len(cc) > 0 {
		b.WriteString("Cc: " + clean(strings.Join(cc, ", ")) + "\r\n")
	}
	b.WriteString("Subject: " + clean(subject) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=\"UTF-8\"\r\n\r\n")
	b.WriteString(body)
	return base64.RawURLEncoding.EncodeToString([]byte(b.String()))
}

// adf wraps plain text in Atlassian Document Format (Jira API v3).
func adf(text string) map[string]any {
	var paras []any
	for _, p := range strings.Split(text, "\n") {
		if strings.TrimSpace(p) == "" {
			continue
		}
		paras = append(paras, map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": p}}})
	}
	if len(paras) == 0 {
		paras = []any{map[string]any{"type": "paragraph", "content": []any{}}}
	}
	return map[string]any{"type": "doc", "version": 1, "content": paras}
}
