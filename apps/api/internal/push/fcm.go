package push

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"golang.org/x/oauth2/google"
)

// fcmSender speaks Firebase Cloud Messaging's HTTP v1 API, authenticated via
// the service account's OAuth2 JWT-bearer flow through
// golang.org/x/oauth2/google — already a project dependency (golang.org/x/
// oauth2 is in go.mod for other Google auth), so this adds no new module.
type fcmSender struct {
	client    *http.Client // pre-authenticated: adds the bearer token itself
	projectID string
	baseURL   string // https://fcm.googleapis.com; overridable in tests
}

func newFCMSender(ctx context.Context, cfg Config) (*fcmSender, error) {
	creds, err := google.JWTConfigFromJSON(cfg.FCMServiceAccountJSON, "https://www.googleapis.com/auth/firebase.messaging")
	if err != nil {
		return nil, fmt.Errorf("FCM_SERVICE_ACCOUNT_JSON: %w", err)
	}
	return &fcmSender{client: creds.Client(ctx), projectID: cfg.FCMProjectID, baseURL: "https://fcm.googleapis.com"}, nil
}

func (f *fcmSender) send(ctx context.Context, deviceToken string, n Notification) error {
	msg := map[string]any{
		"token":        deviceToken,
		"notification": map[string]string{"title": n.Title, "body": n.Body},
	}
	if len(n.Data) > 0 {
		msg["data"] = n.Data
	}
	body, err := json.Marshal(map[string]any{"message": msg})
	if err != nil {
		return err
	}
	url := fmt.Sprintf("%s/v1/projects/%s/messages:send", f.baseURL, f.projectID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("content-type", "application/json")
	resp, err := f.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("fcm %d: %s", resp.StatusCode, string(errBody))
	}
	return nil
}
