package actions

import (
	"context"
	"encoding/json"
	"testing"

	"company-brain/api/internal/connector/providers"

	"github.com/google/uuid"
)

func TestAllRegisteredExecutors(t *testing.T) {
	ctx := context.Background()
	wsID := uuid.New()
	actorID := uuid.New()

	cases := []struct {
		connector   string
		action      string
		payload     string
		failPayload string
		exec        ActionExecutor
	}{
		{
			connector:   "slack",
			action:      "slack_post",
			payload:     `{"text":"Hello team","channel":"#general"}`,
			failPayload: `{"channel":"#general"}`,
			exec:        providers.NewSlackProvider(),
		},
		{
			connector:   "gmail",
			action:      "email_send",
			payload:     `{"to":"alice@example.com","subject":"Meeting notes","body":"Here are notes"}`,
			failPayload: `{"body":"Missing to and subject"}`,
			exec:        providers.NewGmailProvider(),
		},
		{
			connector:   "calendar",
			action:      "calendar_create",
			payload:     `{"summary":"Project Sync","description":"Weekly sync","start_time":"2026-09-15T10:00:00Z","end_time":"2026-09-15T11:00:00Z"}`,
			failPayload: `{"description":"Missing summary"}`,
			exec:        providers.NewGoogleCalendarProvider(),
		},
		{
			connector:   "github",
			action:      "github_issue_create",
			payload:     `{"title":"Fix bug in action engine","body":"Details here","owner":"acme","repo":"core"}`,
			failPayload: `{"body":"Missing title"}`,
			exec:        providers.NewGitHubProvider(),
		},
		{
			connector:   "jira",
			action:      "jira_issue_create",
			payload:     `{"summary":"Implement P3 actions","description":"Details here","project_key":"ENG"}`,
			failPayload: `{"description":"Missing summary"}`,
			exec:        providers.NewJiraProvider(),
		},
	}

	for _, tc := range cases {
		t.Run(tc.connector, func(t *testing.T) {
			if !tc.exec.SupportsAction(tc.action) {
				t.Fatalf("%s does not support %s", tc.connector, tc.action)
			}
			if tc.exec.SupportsAction("unknown_action") {
				t.Fatalf("%s should not support unknown_action", tc.connector)
			}

			// Valid payload (stub mode without credentials returns valid receipt)
			res, err := tc.exec.ExecuteAction(ctx, wsID, actorID, tc.action, json.RawMessage(tc.payload))
			if err != nil {
				t.Fatalf("execute %s failed: %v", tc.connector, err)
			}
			var m map[string]any
			if err := json.Unmarshal(res, &m); err != nil {
				t.Fatalf("unmarshal response for %s: %v", tc.connector, err)
			}
			if m["ok"] != true {
				t.Fatalf("expected ok=true for %s, got %v", tc.connector, m["ok"])
			}

			// Invalid payload fails validation
			_, err = tc.exec.ExecuteAction(ctx, wsID, actorID, tc.action, json.RawMessage(tc.failPayload))
			if err == nil {
				t.Fatalf("expected validation error for invalid payload in %s", tc.connector)
			}
		})
	}
}
