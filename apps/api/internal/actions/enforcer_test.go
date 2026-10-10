package actions

import "testing"

func TestSupportsAction(t *testing.T) {
	cases := []struct {
		connector string
		action    string
		want      bool
	}{
		{"slack", "slack_post", true},
		{"gmail", "email_send", true},
		{"email", "email_send", true},
		{"calendar", "calendar_create", true},
		{"github", "github_issue_create", true},
		{"jira", "jira_issue_create", true},
		{"whatsapp", "whatsapp_send", true},
		{"unknown", "slack_post", false},
		{"slack", "email_send", false},
		{"slack", "unknown_action", false},
	}
	for _, c := range cases {
		if got := SupportsAction(c.connector, c.action); got != c.want {
			t.Errorf("SupportsAction(%s,%s)=%v want %v", c.connector, c.action, got, c.want)
		}
	}
}

// One product: the same catalog applies to every workspace, so a solo
// workspace can post to Slack and a team workspace can send email.
func TestAllowedToAct(t *testing.T) {
	if err := AllowedToAct("slack", "slack_post"); err != nil {
		t.Fatalf("slack_post should be allowed: %v", err)
	}
	if err := AllowedToAct("gmail", "email_send"); err != nil {
		t.Fatalf("email_send should be allowed: %v", err)
	}
	if err := AllowedToAct("slack", "nope"); err != ErrToolNotAllowedForWorkspace {
		t.Fatalf("unknown action: err=%v", err)
	}
}
