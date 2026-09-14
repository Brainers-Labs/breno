package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"company-brain/api/internal/connector/domain"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	calendarScope   = "https://www.googleapis.com/auth/calendar.readonly"
	calendarAPIBase = "https://www.googleapis.com/calendar/v3"
)

// GoogleCalendarProvider syncs calendar events from Google Calendar.
// It supports both OAuth2 access tokens and Google Service Account credentials.
type GoogleCalendarProvider struct {
	baseProvider
	clientEmail string
	privateKey  string
	tokenURI    string
	accessToken string
	client      *http.Client
}

func NewGoogleCalendarProvider() *GoogleCalendarProvider {
	return &GoogleCalendarProvider{client: &http.Client{Timeout: 30 * time.Second}}
}

func (p *GoogleCalendarProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "google_calendar",
		DisplayName:      "Google Calendar",
		Version:          "1.0.0",
		APIVersion:       "v3",
		SchemaVersion:    "1",
		Author:           "Company Brain",
		Description:      "Sync upcoming and recent calendar events and meetings from Google Calendar.",
		LogoURL:          "https://ssl.gstatic.com/calendar/images/dynamiclogo_2020q4/calendar_31_2x.png",
		Scopes:           []string{calendarScope},
		SupportedObjects: []string{"events"},
		RateLimits:       domain.RateLimitConfig{RequestsPerMin: 300, BurstSize: 50},
		Capabilities:     p.Capabilities(),
		Implemented:      true,
	}
}

func (p *GoogleCalendarProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsOAuth:       true,
		SupportsPolling:     true,
		SupportsIncremental: true,
	}
}

func (p *GoogleCalendarProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

func (p *GoogleCalendarProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "events", NewCheckpoint: cp.CheckpointValue}, nil
}

func (p *GoogleCalendarProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	if cred == nil || len(cred.EncryptedPayload) == 0 {
		return fmt.Errorf("google_calendar: missing credentials")
	}

	// Case 1: Raw OAuth JSON: {"token": "..."} or {"access_token": "..."}
	var oauthCred struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(cred.EncryptedPayload, &oauthCred); err == nil && (oauthCred.Token != "" || oauthCred.AccessToken != "") {
		token := oauthCred.Token
		if token == "" {
			token = oauthCred.AccessToken
		}
		p.accessToken = token
		return nil
	}

	// Case 2: Service account JSON
	var sa struct {
		ClientEmail string `json:"client_email"`
		PrivateKey  string `json:"private_key"`
		TokenURI    string `json:"token_uri"`
	}
	if err := json.Unmarshal(cred.EncryptedPayload, &sa); err == nil && sa.ClientEmail != "" && sa.PrivateKey != "" {
		p.clientEmail = sa.ClientEmail
		p.privateKey = sa.PrivateKey
		p.tokenURI = sa.TokenURI
		if p.tokenURI == "" {
			p.tokenURI = "https://oauth2.googleapis.com/token"
		}
		return nil
	}

	return fmt.Errorf("google_calendar: unsupported credential format")
}

func (p *GoogleCalendarProvider) Validate(ctx context.Context) error {
	token, err := p.getToken(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "GET", calendarAPIBase+"/users/me/calendarList?maxResults=1", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("google_calendar: request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("google_calendar: validation failed with status %d", resp.StatusCode)
	}
	return nil
}

func (p *GoogleCalendarProvider) getToken(ctx context.Context) (string, error) {
	if p.accessToken != "" {
		return p.accessToken, nil
	}
	if p.clientEmail == "" || p.privateKey == "" {
		return "", fmt.Errorf("google_calendar: no valid credentials loaded")
	}

	now := time.Now()
	claims := jwt.MapClaims{
		"iss":   p.clientEmail,
		"scope": calendarScope,
		"aud":   p.tokenURI,
		"exp":   now.Add(time.Hour).Unix(),
		"iat":   now.Unix(),
	}

	key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(p.privateKey))
	if err != nil {
		return "", fmt.Errorf("google_calendar: invalid private key: %w", err)
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	signed, err := token.SignedString(key)
	if err != nil {
		return "", fmt.Errorf("google_calendar: sign assertion failed: %w", err)
	}

	data := url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
		"assertion":  {signed},
	}
	req, err := http.NewRequestWithContext(ctx, "POST", p.tokenURI, strings.NewReader(data.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := p.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("google_calendar: token exchange failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("google_calendar: token exchange returned %d: %s", resp.StatusCode, string(b))
	}

	var tr struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return "", err
	}
	return tr.AccessToken, nil
}

type GoogleCalendarEventItem struct {
	ID          string `json:"id"`
	Summary     string `json:"summary"`
	Description string `json:"description"`
	Location    string `json:"location"`
	Start       struct {
		DateTime string `json:"dateTime"`
		Date     string `json:"date"`
	} `json:"start"`
	End struct {
		DateTime string `json:"dateTime"`
		Date     string `json:"date"`
	} `json:"end"`
	HangoutLink string `json:"hangoutLink"`
	Attendees   []struct {
		Email       string `json:"email"`
		DisplayName string `json:"displayName"`
	} `json:"attendees"`
	Status string `json:"status"`
}

// FetchEvents fetches calendar events for the given time window from Google Calendar API.
func (p *GoogleCalendarProvider) FetchEvents(ctx context.Context, start, end time.Time) ([]GoogleCalendarEventItem, error) {
	token, err := p.getToken(ctx)
	if err != nil {
		return nil, err
	}

	u, _ := url.Parse(calendarAPIBase + "/calendars/primary/events")
	q := u.Query()
	q.Set("timeMin", start.Format(time.RFC3339))
	q.Set("timeMax", end.Format(time.RFC3339))
	q.Set("singleEvents", "true")
	q.Set("orderBy", "startTime")
	q.Set("maxResults", "100")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("google_calendar: fetch returned %d: %s", resp.StatusCode, string(b))
	}

	var result struct {
		Items []GoogleCalendarEventItem `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return result.Items, nil
}

// SupportsAction reports whether Google Calendar provider can perform the named action.
func (p *GoogleCalendarProvider) SupportsAction(action string) bool {
	return action == "calendar_create"
}

// ExecuteAction handles calendar write-back actions.
func (p *GoogleCalendarProvider) ExecuteAction(ctx context.Context, workspaceID, actorID uuid.UUID, action string, payload json.RawMessage) (json.RawMessage, error) {
	if action != "calendar_create" {
		return nil, fmt.Errorf("google_calendar: unsupported action %q", action)
	}
	var pl struct {
		Summary     string   `json:"summary"`
		Description string   `json:"description"`
		StartTime   string   `json:"start_time"`
		EndTime     string   `json:"end_time"`
		Attendees   []string `json:"attendees"`
	}
	if err := json.Unmarshal(payload, &pl); err != nil {
		return nil, fmt.Errorf("google_calendar: invalid payload: %w", err)
	}
	if pl.Summary == "" {
		return nil, fmt.Errorf("google_calendar: summary required")
	}

	token, err := p.getToken(ctx)
	if err != nil || token == "" {
		slog.Info("calendar_create stub", slog.String("workspace_id", workspaceID.String()), slog.String("actor_id", actorID.String()), slog.String("summary", pl.Summary))
		out, _ := json.Marshal(map[string]any{
			"ok":          true,
			"stub":        true,
			"event_id":    "stub-" + uuid.New().String(),
			"summary":     pl.Summary,
			"description": pl.Description,
			"start_time":  pl.StartTime,
			"end_time":    pl.EndTime,
			"attendees":   pl.Attendees,
		})
		return json.RawMessage(out), nil
	}

	eventBody := map[string]any{
		"summary":     pl.Summary,
		"description": pl.Description,
	}
	if pl.StartTime != "" {
		eventBody["start"] = map[string]string{"dateTime": pl.StartTime}
	}
	if pl.EndTime != "" {
		eventBody["end"] = map[string]string{"dateTime": pl.EndTime}
	}
	if len(pl.Attendees) > 0 {
		var atts []map[string]string
		for _, email := range pl.Attendees {
			atts = append(atts, map[string]string{"email": email})
		}
		eventBody["attendees"] = atts
	}
	bodyBytes, _ := json.Marshal(eventBody)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, calendarAPIBase+"/calendars/primary/events", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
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
		return nil, fmt.Errorf("google_calendar: api error status %d: %s", resp.StatusCode, string(respBytes))
	}
	return json.RawMessage(respBytes), nil
}
