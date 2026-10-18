package oauth

import (
	"testing"
)

func clearConnectorOAuthEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"CONNECTOR_MICROSOFT_CLIENT_ID", "CONNECTOR_MICROSOFT_CLIENT_SECRET", "CONNECTOR_MICROSOFT_TENANT_ID",
		"CONNECTOR_SALESFORCE_CLIENT_ID", "CONNECTOR_SALESFORCE_CLIENT_SECRET", "CONNECTOR_SALESFORCE_LOGIN_URL",
	} {
		t.Setenv(k, "")
	}
}

func TestRegistry_Config_UnconfiguredProviderReportsUnavailable(t *testing.T) {
	clearConnectorOAuthEnv(t)
	r := NewRegistry("https://api.example.com")

	for _, key := range []string{Microsoft, Salesforce} {
		if _, ok := r.Config(key); ok {
			t.Errorf("%s: expected OAuth to be unavailable with no client id/secret set", key)
		}
	}
}

func TestRegistry_Config_UnknownProviderKey(t *testing.T) {
	r := NewRegistry("https://api.example.com")
	if _, ok := r.Config("not-a-real-provider"); ok {
		t.Error("expected an unknown provider key to report unavailable, not a config")
	}
}

func TestRegistry_Config_GitHubAndSlackHaveNoNativeFlow(t *testing.T) {
	// They connect through Nango (ADR-015); a stray client id must not revive a second path.
	t.Setenv("CONNECTOR_GITHUB_CLIENT_ID", "id")
	t.Setenv("CONNECTOR_GITHUB_CLIENT_SECRET", "secret")
	t.Setenv("CONNECTOR_SLACK_CLIENT_ID", "id")
	t.Setenv("CONNECTOR_SLACK_CLIENT_SECRET", "secret")
	r := NewRegistry("https://api.example.com")
	for _, key := range []string{"github", "slack"} {
		if _, ok := r.Config(key); ok {
			t.Errorf("%s: native OAuth must stay removed; it connects through Nango", key)
		}
	}
}

func TestRegistry_Config_MicrosoftDefaultsToCommonTenant(t *testing.T) {
	clearConnectorOAuthEnv(t)
	t.Setenv("CONNECTOR_MICROSOFT_CLIENT_ID", "id")
	t.Setenv("CONNECTOR_MICROSOFT_CLIENT_SECRET", "secret")
	r := NewRegistry("https://api.example.com")

	cfg, ok := r.Config(Microsoft)
	if !ok {
		t.Fatal("expected Microsoft OAuth to be available")
	}
	if cfg.Endpoint.AuthURL != "https://login.microsoftonline.com/common/oauth2/v2.0/authorize" {
		t.Errorf("AuthURL = %q, want the 'common' tenant by default", cfg.Endpoint.AuthURL)
	}
}

func TestRegistry_Config_MicrosoftHonorsExplicitTenant(t *testing.T) {
	clearConnectorOAuthEnv(t)
	t.Setenv("CONNECTOR_MICROSOFT_CLIENT_ID", "id")
	t.Setenv("CONNECTOR_MICROSOFT_CLIENT_SECRET", "secret")
	t.Setenv("CONNECTOR_MICROSOFT_TENANT_ID", "my-tenant-guid")
	r := NewRegistry("https://api.example.com")

	cfg, _ := r.Config(Microsoft)
	if cfg.Endpoint.AuthURL != "https://login.microsoftonline.com/my-tenant-guid/oauth2/v2.0/authorize" {
		t.Errorf("AuthURL = %q, want the explicit tenant id used", cfg.Endpoint.AuthURL)
	}
}

func TestRegistry_Config_SalesforceDefaultsToProductionLogin(t *testing.T) {
	clearConnectorOAuthEnv(t)
	t.Setenv("CONNECTOR_SALESFORCE_CLIENT_ID", "id")
	t.Setenv("CONNECTOR_SALESFORCE_CLIENT_SECRET", "secret")
	r := NewRegistry("https://api.example.com")

	cfg, ok := r.Config(Salesforce)
	if !ok {
		t.Fatal("expected Salesforce OAuth to be available")
	}
	if cfg.Endpoint.AuthURL != "https://login.salesforce.com/services/oauth2/authorize" {
		t.Errorf("AuthURL = %q", cfg.Endpoint.AuthURL)
	}
}

func TestRegistry_Config_SalesforceHonorsSandboxLoginURL(t *testing.T) {
	clearConnectorOAuthEnv(t)
	t.Setenv("CONNECTOR_SALESFORCE_CLIENT_ID", "id")
	t.Setenv("CONNECTOR_SALESFORCE_CLIENT_SECRET", "secret")
	t.Setenv("CONNECTOR_SALESFORCE_LOGIN_URL", "https://test.salesforce.com")
	r := NewRegistry("https://api.example.com")

	cfg, _ := r.Config(Salesforce)
	if cfg.Endpoint.AuthURL != "https://test.salesforce.com/services/oauth2/authorize" {
		t.Errorf("AuthURL = %q, want the sandbox login URL honored", cfg.Endpoint.AuthURL)
	}
}
