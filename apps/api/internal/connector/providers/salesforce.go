package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"company-brain/api/internal/connector/domain"
)

// SalesforceProvider syncs Salesforce Accounts as knowledge-base documents
// via SOQL over the REST API.
//
// Credential payload: {"token": "...", "refresh_token": "...", "instance_url": "..."}
// — instance_url is Salesforce-specific: every REST call after login must
// go to the org's own instance (e.g. https://na1.salesforce.com), not the
// shared login host, and the OAuth token response is what tells us that
// per-org value; connector_handler.go's Callback carries it through
// unchanged since Salesforce's token JSON already includes it.
type SalesforceProvider struct {
	baseProvider
	token       string
	instanceURL string
	apiVersion  string
	client      *http.Client
}

func NewSalesforceProvider() *SalesforceProvider {
	return &SalesforceProvider{apiVersion: "v59.0", client: &http.Client{Timeout: 30 * time.Second}}
}

func (p *SalesforceProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "salesforce",
		DisplayName:      "Salesforce",
		Version:          "1.0.0",
		APIVersion:       "v59.0",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync Salesforce accounts, opportunities, and cases.",
		LogoURL:          "https://c1.sfdcstatic.com/content/dam/sfdc-docs/www/logos/logo-salesforce.svg",
		Scopes:           []string{"api", "refresh_token"},
		SupportedObjects: []string{"documents"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 69, BurstSize: 10},
		Capabilities:     p.Capabilities(),
		Implemented:      true,
	}
}

func (p *SalesforceProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsIncremental: true,
		IngestKinds:         []string{"documents"},
	}
}

func (p *SalesforceProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	if cfg != nil && cfg.Config != nil {
		if v, ok := cfg.Config["api_version"].(string); ok && v != "" {
			p.apiVersion = v
		}
	}
	return nil
}

type salesforceCredentialPayload struct {
	Token        string `json:"token"`
	RefreshToken string `json:"refresh_token"`
	InstanceURL  string `json:"instance_url"`
}

func (p *SalesforceProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	if cred == nil || len(cred.EncryptedPayload) == 0 {
		return fmt.Errorf("salesforce: no credential configured")
	}
	var payload salesforceCredentialPayload
	if err := json.Unmarshal(cred.EncryptedPayload, &payload); err != nil {
		return fmt.Errorf("salesforce: invalid credential payload: %w", err)
	}
	if payload.Token == "" || payload.InstanceURL == "" {
		return fmt.Errorf("salesforce: credential payload requires both token and instance_url")
	}
	p.token = payload.Token
	p.instanceURL = strings.TrimRight(payload.InstanceURL, "/")
	return nil
}

func (p *SalesforceProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("salesforce: no token configured")
	}
	var result struct {
		Records []json.RawMessage `json:"records"`
	}
	if err := p.query(ctx, "SELECT Id FROM Account LIMIT 1", &result); err != nil {
		return fmt.Errorf("salesforce: token validation failed: %w", err)
	}
	return nil
}

// RefreshCredentials exchanges the stored refresh_token for a new access
// token. Unlike Microsoft, Salesforce refresh tokens don't rotate — the
// same one keeps working until the user revokes it. instance_url is
// preserved from the existing credential since the refresh response
// doesn't repeat it in every configuration.
func (p *SalesforceProvider) RefreshCredentials(ctx context.Context, cred *domain.ConnectorCredential) (*domain.ConnectorCredential, error) {
	var current salesforceCredentialPayload
	if err := json.Unmarshal(cred.EncryptedPayload, &current); err != nil {
		return nil, fmt.Errorf("salesforce: invalid stored credential: %w", err)
	}
	if current.RefreshToken == "" {
		return nil, fmt.Errorf("salesforce: no refresh_token on file — user must reconnect")
	}

	clientID := os.Getenv("CONNECTOR_SALESFORCE_CLIENT_ID")
	clientSecret := os.Getenv("CONNECTOR_SALESFORCE_CLIENT_SECRET")
	if clientID == "" || clientSecret == "" {
		return nil, fmt.Errorf("salesforce: CONNECTOR_SALESFORCE_CLIENT_ID/SECRET not configured")
	}
	loginURL := os.Getenv("CONNECTOR_SALESFORCE_LOGIN_URL")
	if loginURL == "" {
		loginURL = "https://login.salesforce.com"
	}

	form := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"refresh_token": {current.RefreshToken},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, loginURL+"/services/oauth2/token", strings.NewReader(form.Encode())) // #nosec G704 -- URL is the operator/provider-configured API endpoint; calls are timeout-bounded
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := p.client.Do(req) // #nosec G704 -- URL is the operator/provider-configured API endpoint; calls are timeout-bounded
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("salesforce: token refresh returned %d: %.300s", resp.StatusCode, string(body))
	}

	var result struct {
		AccessToken string `json:"access_token"`
		InstanceURL string `json:"instance_url"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("salesforce: invalid token refresh response: %w", err)
	}
	if result.AccessToken == "" {
		return nil, fmt.Errorf("salesforce: token refresh response had no access_token")
	}
	instanceURL := result.InstanceURL
	if instanceURL == "" {
		instanceURL = current.InstanceURL
	}

	newPayload, err := json.Marshal(salesforceCredentialPayload{
		Token:        result.AccessToken,
		RefreshToken: current.RefreshToken, // #nosec G117 -- credential payload is encrypted before storage
		InstanceURL:  instanceURL,
	})
	if err != nil {
		return nil, err
	}
	refreshed := *cred
	refreshed.EncryptedPayload = newPayload
	return &refreshed, nil
}

func (p *SalesforceProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	since := cp.CheckpointValue
	if since == "" {
		since = time.Now().Add(-24 * 365 * time.Hour).UTC().Format("2006-01-02T15:04:05Z")
	}
	soql := fmt.Sprintf(
		"SELECT Id,Name,Industry,Website,Phone,Description,LastModifiedDate FROM Account WHERE LastModifiedDate > %s ORDER BY LastModifiedDate ASC LIMIT 500",
		since)

	var result struct {
		Records []struct {
			ID               string    `json:"Id"`
			Name             string    `json:"Name"`
			Industry         string    `json:"Industry"`
			Website          string    `json:"Website"`
			Phone            string    `json:"Phone"`
			Description      string    `json:"Description"`
			LastModifiedDate time.Time `json:"LastModifiedDate"`
		} `json:"records"`
		Done           bool   `json:"done"`
		NextRecordsURL string `json:"nextRecordsUrl"`
	}
	if err := p.query(ctx, soql, &result); err != nil {
		return nil, fmt.Errorf("salesforce: query accounts: %w", err)
	}

	var docs []*domain.CanonicalDocument
	newest := since
	for _, acc := range result.Records {
		var b strings.Builder
		if acc.Industry != "" {
			fmt.Fprintf(&b, "Industry: %s\n", acc.Industry)
		}
		if acc.Website != "" {
			fmt.Fprintf(&b, "Website: %s\n", acc.Website)
		}
		if acc.Phone != "" {
			fmt.Fprintf(&b, "Phone: %s\n", acc.Phone)
		}
		if acc.Description != "" {
			fmt.Fprintf(&b, "\n%s\n", acc.Description)
		}
		docs = append(docs, &domain.CanonicalDocument{
			ExternalID:  "salesforce-account-" + acc.ID,
			Title:       acc.Name,
			Content:     b.String(),
			ContentType: "text/plain",
			SourceURL:   p.instanceURL + "/" + acc.ID,
			Tags:        []string{"salesforce", "account"},
			Metadata:    map[string]string{"salesforce_id": acc.ID},
			UpdatedAt:   acc.LastModifiedDate,
		})
		if ts := acc.LastModifiedDate.UTC().Format("2006-01-02T15:04:05Z"); ts > newest {
			newest = ts
		}
	}

	return &domain.SyncResult{
		ObjectType:    "documents",
		Documents:     docs,
		NewCheckpoint: newest,
		ItemsTotal:    len(docs),
		HasMore:       !result.Done,
	}, nil
}

func (p *SalesforceProvider) query(ctx context.Context, soql string, out interface{}) error {
	q := url.Values{"q": {soql}}
	path := fmt.Sprintf("/services/data/%s/query?%s", p.apiVersion, q.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.instanceURL+path, nil)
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
	if resp.StatusCode == http.StatusUnauthorized {
		return domain.ErrCredentialExpired
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return domain.NewHTTPError("salesforce query", resp, body)
	}
	return json.Unmarshal(body, out)
}
