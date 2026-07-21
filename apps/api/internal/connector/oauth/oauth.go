// Package oauth provides the generic "Login with X" authorization-code flow
// shared by every OAuth-capable connector provider (GitHub, Slack, the
// Microsoft Graph family — Teams/OneDrive/Outlook/SharePoint — and
// Salesforce). One flow, parameterized per provider: build the provider's
// oauth2.Config from environment-supplied client credentials, redirect the
// user to authorize, exchange the returned code for a token on callback.
//
// A provider with no client_id/secret configured simply has OAuth
// unavailable (IsConfigured reports false) — manual token/key entry (where
// the provider supports it) still works independently of this package.
package oauth

import (
	"fmt"
	"os"

	"golang.org/x/oauth2"
)

// ProviderKey names for env var lookup and route registration.
const (
	GitHub     = "github"
	Slack      = "slack"
	Microsoft  = "microsoft" // shared by teams, onedrive, outlook, sharepoint
	Salesforce = "salesforce"
)

// ConfigKeyForConnector maps a connector's own provider_name (what the
// database and the connector registry key on) to the OAuth config key that
// actually has a client id/secret/redirect_uri — the two only coincide for
// GitHub/Slack/Salesforce. Teams, OneDrive, Outlook, and SharePoint are four
// distinct connectors sharing one Entra app registration, so they all
// resolve to the same "microsoft" config.
func ConfigKeyForConnector(connectorProviderName string) string {
	switch connectorProviderName {
	case "microsoft_teams", "onedrive", "outlook", "sharepoint":
		return Microsoft
	default:
		return connectorProviderName
	}
}

// Registry resolves a provider key to its oauth2.Config, built lazily from
// environment variables so a deployment with no OAuth apps registered yet
// still boots cleanly (every config is simply unavailable).
type Registry struct {
	redirectBase string
	overrides    map[string]*oauth2.Config
}

// NewRegistry builds the OAuth config registry. redirectBase is this
// deployment's own public origin (e.g. https://api.example.com), used to
// construct each provider's callback URL — it must exactly match what's
// registered in that provider's OAuth app settings.
func NewRegistry(redirectBase string) *Registry {
	return &Registry{redirectBase: redirectBase}
}

// NewRegistryWithConfigOverrideForTest returns a Registry whose Config(key)
// resolves to a synthetic oauth2.Config pointing at a local test server
// (authURL/tokenURL both set to testServerURL) instead of any real
// provider's endpoints — so tests can drive a real authorization-code
// exchange (via oauth2.Config.Exchange) against an httptest.Server without
// ever reaching a live provider. Not used outside test code.
func NewRegistryWithConfigOverrideForTest(providerKey, testServerURL string) *Registry {
	return &Registry{
		overrides: map[string]*oauth2.Config{
			providerKey: {
				ClientID:     "test-client-id",
				ClientSecret: "test-client-secret",
				Endpoint: oauth2.Endpoint{
					AuthURL:  testServerURL + "/authorize",
					TokenURL: testServerURL + "/token",
				},
				RedirectURL: "https://api.example.com/api/v1/connectors/oauth/" + providerKey + "/callback",
			},
		},
	}
}

// Config returns the oauth2.Config for a provider key, or false if that
// provider has no OAuth app configured (missing client id/secret).
func (r *Registry) Config(providerKey string) (*oauth2.Config, bool) {
	if cfg, ok := r.overrides[providerKey]; ok {
		return cfg, true
	}
	switch providerKey {
	case GitHub:
		return r.githubConfig()
	case Slack:
		return r.slackConfig()
	case Microsoft:
		return r.microsoftConfig()
	case Salesforce:
		return r.salesforceConfig()
	default:
		return nil, false
	}
}

func envPair(prefix string) (id, secret string, ok bool) {
	id = os.Getenv(prefix + "_CLIENT_ID")
	secret = os.Getenv(prefix + "_CLIENT_SECRET")
	return id, secret, id != "" && secret != ""
}

func (r *Registry) githubConfig() (*oauth2.Config, bool) {
	id, secret, ok := envPair("CONNECTOR_GITHUB")
	if !ok {
		return nil, false
	}
	return &oauth2.Config{
		ClientID:     id,
		ClientSecret: secret,
		Scopes:       []string{"repo", "read:org", "read:user"},
		Endpoint: oauth2.Endpoint{
			AuthURL:  "https://github.com/login/oauth/authorize",
			TokenURL: "https://github.com/login/oauth/access_token",
		},
		RedirectURL: r.redirectBase + "/api/v1/connectors/oauth/github/callback",
	}, true
}

func (r *Registry) slackConfig() (*oauth2.Config, bool) {
	id, secret, ok := envPair("CONNECTOR_SLACK")
	if !ok {
		return nil, false
	}
	return &oauth2.Config{
		ClientID:     id,
		ClientSecret: secret,
		// Bot-token scopes matching SlackProvider's Manifest — the OAuth
		// exchange returns the bot token directly for these.
		Scopes: []string{"channels:read", "channels:history", "files:read", "users:read"},
		Endpoint: oauth2.Endpoint{
			AuthURL:  "https://slack.com/oauth/v2/authorize",
			TokenURL: "https://slack.com/api/oauth.v2.access",
		},
		RedirectURL: r.redirectBase + "/api/v1/connectors/oauth/slack/callback",
	}, true
}

// microsoftConfig covers Teams, OneDrive, Outlook, and SharePoint — all four
// are Microsoft Graph resources behind one Entra (Azure AD) app registration,
// so they share one client id/secret and one token, scoped broadly at
// authorize time. CONNECTOR_MICROSOFT_TENANT_ID defaults to "common" (any
// work/school or personal account) if unset — set it to a specific tenant id
// to restrict logins to one organization's directory.
func (r *Registry) microsoftConfig() (*oauth2.Config, bool) {
	id, secret, ok := envPair("CONNECTOR_MICROSOFT")
	if !ok {
		return nil, false
	}
	tenant := os.Getenv("CONNECTOR_MICROSOFT_TENANT_ID")
	if tenant == "" {
		tenant = "common"
	}
	return &oauth2.Config{
		ClientID:     id,
		ClientSecret: secret,
		Scopes: []string{
			"offline_access", // refresh tokens
			"https://graph.microsoft.com/Files.Read.All",
			"https://graph.microsoft.com/Sites.Read.All",
			"https://graph.microsoft.com/Mail.Read",
			"https://graph.microsoft.com/ChannelMessage.Read.All",
			"https://graph.microsoft.com/Team.ReadBasic.All",
		},
		Endpoint: oauth2.Endpoint{
			AuthURL:  fmt.Sprintf("https://login.microsoftonline.com/%s/oauth2/v2.0/authorize", tenant),
			TokenURL: fmt.Sprintf("https://login.microsoftonline.com/%s/oauth2/v2.0/token", tenant),
		},
		RedirectURL: r.redirectBase + "/api/v1/connectors/oauth/microsoft/callback",
	}, true
}

// salesforceConfig points at production login by default;
// CONNECTOR_SALESFORCE_LOGIN_URL overrides it to
// https://test.salesforce.com for a sandbox org, or a My Domain URL.
func (r *Registry) salesforceConfig() (*oauth2.Config, bool) {
	id, secret, ok := envPair("CONNECTOR_SALESFORCE")
	if !ok {
		return nil, false
	}
	loginURL := os.Getenv("CONNECTOR_SALESFORCE_LOGIN_URL")
	if loginURL == "" {
		loginURL = "https://login.salesforce.com"
	}
	return &oauth2.Config{
		ClientID:     id,
		ClientSecret: secret,
		Scopes:       []string{"api", "refresh_token"},
		Endpoint: oauth2.Endpoint{
			AuthURL:  loginURL + "/services/oauth2/authorize",
			TokenURL: loginURL + "/services/oauth2/token",
		},
		RedirectURL: r.redirectBase + "/api/v1/connectors/oauth/salesforce/callback",
	}, true
}
