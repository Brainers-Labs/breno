package nango

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

// IntegrationCredentials is Breno's developer-app credentials for one
// provider, as Nango stores them.
type IntegrationCredentials struct {
	Type         string `json:"type"` // OAUTH2 or CUSTOM (GitHub App)
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	Scopes       string `json:"scopes,omitempty"`
	AppID        string `json:"app_id,omitempty"`
	AppLink      string `json:"app_link,omitempty"`
	PrivateKey   string `json:"private_key,omitempty"`
}

// IntegrationSpec is an integration to create or update in Nango.
type IntegrationSpec struct {
	UniqueKey   string                  `json:"unique_key"`
	Provider    string                  `json:"provider"`
	DisplayName string                  `json:"display_name"`
	Credentials *IntegrationCredentials `json:"credentials,omitempty"`
}

// UpsertIntegration updates the integration, creating it if it doesn't
// exist. It reports whether it was created.
func (c *Client) UpsertIntegration(ctx context.Context, s IntegrationSpec) (created bool, err error) {
	patch := map[string]any{"display_name": s.DisplayName}
	if s.Credentials != nil {
		patch["credentials"] = s.Credentials
	}
	err = c.call(ctx, http.MethodPatch, "/integrations/"+url.PathEscape(s.UniqueKey), nil, patch, nil)
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
		return true, c.call(ctx, http.MethodPost, "/integrations", nil, s, nil)
	}
	return false, err
}

// CoreIntegration is one of the integrations Breno's core tools use
// (ADR-015), with the environment variables holding its developer app.
type CoreIntegration struct {
	Key, Provider, DisplayName string
	// Env names for the client ID and secret; empty for token-based
	// integrations that need no developer app.
	ClientIDEnv, ClientSecretEnv string
	Scopes                       string // comma-separated
	// GitHub App only: the app's ID, public link and private key file.
	AppIDEnv, AppLinkEnv, PrivateKeyFileEnv string
	// OptInEnv set to "true" adds OptInScopes (permissions that need a
	// deliberate decision, e.g. reading mail).
	OptInEnv, OptInScopes string
}

// Core is the catalog `nango-setup` registers. Google's apps share one OAuth
// client with different scopes. Keys are what users see in URLs and what
// actions resolve connections by (via the provider).
// #nosec G101 -- environment variable names, not credentials
var Core = []CoreIntegration{
	{Key: "google-mail", Provider: "google-mail", DisplayName: "Gmail",
		ClientIDEnv: "GOOGLE_CLIENT_ID", ClientSecretEnv: "GOOGLE_CLIENT_SECRET",
		Scopes: "https://www.googleapis.com/auth/gmail.send",
		// Reading mail (Gmail sync) is a Google "restricted" scope: it needs
		// Google's security assessment before production, so it's opt-in.
		OptInEnv: "GOOGLE_MAIL_READ", OptInScopes: "https://www.googleapis.com/auth/gmail.readonly"},
	{Key: "google-calendar", Provider: "google-calendar", DisplayName: "Google Calendar",
		ClientIDEnv: "GOOGLE_CLIENT_ID", ClientSecretEnv: "GOOGLE_CLIENT_SECRET",
		Scopes: "https://www.googleapis.com/auth/calendar.events"},
	{Key: "google-drive", Provider: "google-drive", DisplayName: "Google Drive",
		ClientIDEnv: "GOOGLE_CLIENT_ID", ClientSecretEnv: "GOOGLE_CLIENT_SECRET",
		Scopes: "https://www.googleapis.com/auth/drive.readonly"},
	{Key: "slack", Provider: "slack", DisplayName: "Slack",
		ClientIDEnv: "SLACK_CLIENT_ID", ClientSecretEnv: "SLACK_CLIENT_SECRET",
		// The sync (providers/slack.go) reads channel history, files and user names,
		// so those scopes are requested up front. With only chat:write and
		// channels:read, Slack answers every history call with missing_scope.
		Scopes: "chat:write,channels:read,channels:history,files:read,users:read"},
	{Key: "github", Provider: "github-app-oauth", DisplayName: "GitHub",
		ClientIDEnv: "GITHUB_APP_CLIENT_ID", ClientSecretEnv: "GITHUB_APP_CLIENT_SECRET",
		AppIDEnv: "GITHUB_APP_ID", AppLinkEnv: "GITHUB_APP_LINK", PrivateKeyFileEnv: "GITHUB_APP_PRIVATE_KEY_FILE"},
	{Key: "github-pat", Provider: "github-pat", DisplayName: "GitHub (token)"},
	{Key: "jira", Provider: "jira", DisplayName: "Jira",
		ClientIDEnv: "ATLASSIAN_CLIENT_ID", ClientSecretEnv: "ATLASSIAN_CLIENT_SECRET",
		Scopes: "read:jira-work,write:jira-work,read:jira-user,offline_access"},
	{Key: "linear", Provider: "linear", DisplayName: "Linear",
		ClientIDEnv: "LINEAR_CLIENT_ID", ClientSecretEnv: "LINEAR_CLIENT_SECRET",
		Scopes: "read,write"},
	{Key: "notion", Provider: "notion", DisplayName: "Notion",
		ClientIDEnv: "NOTION_CLIENT_ID", ClientSecretEnv: "NOTION_CLIENT_SECRET"},
}

// envNames lists every variable the integration reads.
func (ci CoreIntegration) envNames() []string {
	var out []string
	for _, n := range []string{ci.ClientIDEnv, ci.ClientSecretEnv, ci.AppIDEnv, ci.AppLinkEnv, ci.PrivateKeyFileEnv} {
		if n != "" {
			out = append(out, n)
		}
	}
	return out
}

// PlanStatus says what setup will do with one integration.
type PlanStatus string

const (
	PlanReady      PlanStatus = "ready"      // all credentials present
	PlanNoApp      PlanStatus = "no-app"     // token-based, needs no developer app
	PlanNotSet     PlanStatus = "not-set"    // no credentials yet: skipped
	PlanIncomplete PlanStatus = "incomplete" // some set, some missing: error
)

// PlanItem is one integration's setup plan. Spec is set for ready and
// no-app items; Missing lists unset variables otherwise.
type PlanItem struct {
	Integration CoreIntegration
	Status      PlanStatus
	Spec        *IntegrationSpec
	Missing     []string
	Err         error
}

// Plan works out, from the environment, which core integrations can be
// registered. readFile loads the GitHub App private key.
func Plan(getenv func(string) string, readFile func(string) ([]byte, error)) []PlanItem {
	var out []PlanItem
	for _, ci := range Core {
		item := PlanItem{Integration: ci}
		names := ci.envNames()
		if len(names) == 0 {
			item.Status = PlanNoApp
			item.Spec = &IntegrationSpec{UniqueKey: ci.Key, Provider: ci.Provider, DisplayName: ci.DisplayName}
			out = append(out, item)
			continue
		}
		for _, n := range names {
			if strings.TrimSpace(getenv(n)) == "" {
				item.Missing = append(item.Missing, n)
			}
		}
		switch {
		case len(item.Missing) == len(names):
			item.Status = PlanNotSet
		case len(item.Missing) > 0:
			item.Status = PlanIncomplete
		default:
			item.Status = PlanReady
			creds := &IntegrationCredentials{
				Type:         "OAUTH2",
				ClientID:     strings.TrimSpace(getenv(ci.ClientIDEnv)),
				ClientSecret: strings.TrimSpace(getenv(ci.ClientSecretEnv)),
				Scopes:       ci.Scopes,
			}
			if ci.OptInEnv != "" && strings.EqualFold(strings.TrimSpace(getenv(ci.OptInEnv)), "true") {
				creds.Scopes = strings.Trim(creds.Scopes+","+ci.OptInScopes, ",")
			}
			if ci.PrivateKeyFileEnv != "" {
				key, err := readFile(strings.TrimSpace(getenv(ci.PrivateKeyFileEnv)))
				if err != nil {
					item.Status, item.Err = PlanIncomplete, fmt.Errorf("%s: %w", ci.PrivateKeyFileEnv, err)
					break
				}
				pem := strings.TrimSpace(string(key))
				if !strings.HasPrefix(pem, "-----BEGIN RSA PRIVATE KEY-----") {
					// Nango accepts only PKCS#1, which is what GitHub downloads.
					item.Status, item.Err = PlanIncomplete, fmt.Errorf("%s: expected the .pem GitHub generated (BEGIN RSA PRIVATE KEY)", ci.PrivateKeyFileEnv)
					break
				}
				creds.Type = "CUSTOM"
				creds.Scopes = ""
				creds.AppID = strings.TrimSpace(getenv(ci.AppIDEnv))
				creds.AppLink = strings.TrimSpace(getenv(ci.AppLinkEnv))
				creds.PrivateKey = pem
			}
			if item.Err == nil {
				item.Spec = &IntegrationSpec{UniqueKey: ci.Key, Provider: ci.Provider, DisplayName: ci.DisplayName, Credentials: creds}
			}
		}
		out = append(out, item)
	}
	return out
}

// EnvNames is every variable the core catalog reads, for templates.
func EnvNames() []string {
	seen := map[string]bool{}
	var out []string
	for _, ci := range Core {
		names := ci.envNames()
		if ci.OptInEnv != "" {
			names = append(names, ci.OptInEnv)
		}
		for _, n := range names {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	sort.Strings(out)
	return out
}
