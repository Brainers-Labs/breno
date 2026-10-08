package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"company-brain/api/internal/connector/domain"
)

// HubSpotProvider syncs HubSpot CRM contacts as knowledge-base documents.
//
// Credential payload (ConnectorCredential.EncryptedPayload, JSON):
//   - {"token": "<private app access token or OAuth access token>"}
type HubSpotProvider struct {
	baseProvider
	token  string
	client *http.Client
}

func NewHubSpotProvider() *HubSpotProvider {
	return &HubSpotProvider{client: &http.Client{Timeout: 30 * time.Second}}
}

func (p *HubSpotProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "hubspot",
		DisplayName:      "HubSpot",
		Version:          "1.0.0",
		APIVersion:       "v3",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync HubSpot contacts, deals, and support tickets.",
		LogoURL:          "https://www.hubspot.com/hubfs/HubSpot_Logos/HubSpot-Inversed-Favicon.png",
		Scopes:           []string{"crm.objects.contacts.read"},
		SupportedObjects: []string{"documents"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 100, BurstSize: 10},
		Capabilities:     p.Capabilities(),
		Implemented:      true,
	}
}

func (p *HubSpotProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsAPIKey:      true,
		SupportsPolling:     true,
		SupportsIncremental: true,
		IngestKinds:         []string{"documents"},
	}
}

func (p *HubSpotProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *HubSpotProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	if cred == nil || len(cred.EncryptedPayload) == 0 {
		return fmt.Errorf("hubspot: no credential configured")
	}
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(cred.EncryptedPayload, &payload); err != nil {
		return fmt.Errorf("hubspot: invalid credential payload: %w", err)
	}
	if payload.Token == "" {
		return fmt.Errorf("hubspot: credential payload has no token")
	}
	p.token = payload.Token
	return nil
}

func (p *HubSpotProvider) Validate(ctx context.Context) error {
	if p.token == "" {
		return fmt.Errorf("hubspot: no token configured")
	}
	var out struct {
		Results []json.RawMessage `json:"results"`
	}
	if err := p.get(ctx, "/crm/v3/objects/contacts?limit=1", &out); err != nil {
		return fmt.Errorf("hubspot: token validation failed: %w", err)
	}
	return nil
}

type hubspotContact struct {
	ID         string            `json:"id"`
	Properties map[string]string `json:"properties"`
	CreatedAt  time.Time         `json:"createdAt"`
	UpdatedAt  time.Time         `json:"updatedAt"`
}

type hubspotSearchResult struct {
	Results []hubspotContact `json:"results"`
	Paging  *struct {
		Next struct {
			After string `json:"after"`
		} `json:"next"`
	} `json:"paging"`
}

// SyncDocuments pulls contacts modified since the checkpoint (a millisecond
// unix timestamp, per HubSpot's search filter format) via the CRM Search
// API, representing each as a short text summary document.
func (p *HubSpotProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	cur := parsePaged(cp.CheckpointValue)
	since := cur.Since
	if since == "" {
		since = "0"
	}

	var docs []*domain.CanonicalDocument
	newest := since
	if cur.Newest != "" {
		newest = cur.Newest
	}
	after := cur.Page   // resume where a previous batch left off
	const maxPages = 10 // per batch; more batches while HasMore

	for page := 0; page < maxPages; page++ {
		reqBody := map[string]interface{}{
			"filterGroups": []map[string]interface{}{{
				"filters": []map[string]interface{}{{
					"propertyName": "lastmodifieddate",
					"operator":     "GT",
					"value":        since,
				}},
			}},
			"sorts":      []map[string]string{{"propertyName": "lastmodifieddate", "direction": "ASCENDING"}},
			"properties": []string{"firstname", "lastname", "email", "company", "jobtitle", "phone"},
			"limit":      100,
		}
		if after != "" {
			reqBody["after"] = after
		}

		var result hubspotSearchResult
		if err := p.post(ctx, "/crm/v3/objects/contacts/search", reqBody, &result); err != nil {
			return nil, fmt.Errorf("hubspot: search contacts: %w", err)
		}

		for _, c := range result.Results {
			docs = append(docs, &domain.CanonicalDocument{
				ExternalID:  "hubspot-contact-" + c.ID,
				Title:       contactName(c.Properties),
				Content:     contactSummary(c.Properties),
				ContentType: "text/plain",
				Tags:        []string{"hubspot", "contact"},
				Metadata:    map[string]string{"hubspot_contact_id": c.ID},
				CreatedAt:   c.CreatedAt,
				UpdatedAt:   c.UpdatedAt,
			})
			if ms := c.UpdatedAt.UnixMilli(); strconv.FormatInt(ms, 10) > newest {
				newest = strconv.FormatInt(ms, 10)
			}
		}

		if result.Paging == nil || result.Paging.Next.After == "" {
			after = ""
			break
		}
		after = result.Paging.Next.After
	}
	checkpoint, hasMore := cur.next(after, newest)

	return &domain.SyncResult{
		ObjectType:    "documents",
		Documents:     docs,
		NewCheckpoint: checkpoint,
		HasMore:       hasMore,
		ItemsTotal:    len(docs),
	}, nil
}

func contactName(props map[string]string) string {
	name := strings.TrimSpace(props["firstname"] + " " + props["lastname"])
	if name == "" {
		name = props["email"]
	}
	if name == "" {
		name = "Unnamed contact"
	}
	return name
}

func contactSummary(props map[string]string) string {
	var b strings.Builder
	for _, k := range []string{"email", "company", "jobtitle", "phone"} {
		if v := props[k]; v != "" {
			fmt.Fprintf(&b, "%s: %s\n", k, v)
		}
	}
	return b.String()
}

// ─── HTTP helpers ─────────────────────────────────────────────────────────────

func (p *HubSpotProvider) get(ctx context.Context, path string, out interface{}) error {
	return p.do(ctx, http.MethodGet, path, nil, out)
}

func (p *HubSpotProvider) post(ctx context.Context, path string, body interface{}, out interface{}) error {
	return p.do(ctx, http.MethodPost, path, body, out)
}

func (p *HubSpotProvider) do(ctx context.Context, method, path string, body interface{}, out interface{}) error {
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, "https://api.hubapi.com"+path, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return domain.NewHTTPError("hubspot "+path, resp, respBody)
	}
	return json.Unmarshal(respBody, out)
}
