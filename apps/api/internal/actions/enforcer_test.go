package actions

import (
	"testing"

	"company-brain/api/internal/workspace"
)

func TestSupportsAction(t *testing.T) {
	cases := []struct {
		wsType    workspace.Type
		connector string
		action    string
		want      bool
	}{
		{workspace.TypePersonal, "slack", "slack_post", false},
		{workspace.TypeOrganization, "slack", "slack_post", true},
		{workspace.TypePersonal, "gmail", "email_send", true},
		{workspace.TypePersonal, "email", "email_send", true},
		{workspace.TypeOrganization, "gmail", "email_send", false},
		{workspace.TypePersonal, "calendar", "calendar_create", true},
		{workspace.TypeOrganization, "github", "github_issue_create", true},
		{workspace.TypePersonal, "github", "github_issue_create", false},
		{workspace.TypeOrganization, "unknown", "slack_post", false},
		{workspace.TypePersonal, "slack", "email_send", false},
		{workspace.TypeOrganization, "slack", "unknown_action", false},
	}
	for _, c := range cases {
		got := SupportsAction(c.wsType, c.connector, c.action)
		if got != c.want {
			t.Fatalf("SupportsAction(%s,%s,%s)=%v want %v", c.wsType, c.connector, c.action, got, c.want)
		}
	}
}

func TestAllowedToAct(t *testing.T) {
	if err := AllowedToAct(workspace.TypePersonal, "slack", "slack_post"); err != ErrToolNotAllowedForWorkspace {
		t.Fatalf("personal slack should be denied: %v", err)
	}
	if err := AllowedToAct(workspace.TypeOrganization, "slack", "slack_post"); err != nil {
		t.Fatalf("org slack should be allowed: %v", err)
	}
}
