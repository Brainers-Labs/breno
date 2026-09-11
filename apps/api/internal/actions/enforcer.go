package actions

import (
	"company-brain/api/internal/workspace"
)

// allowList maps workspace type → connector → allowed actions.
// Personal: Calendar/Gmail/WhatsApp ; Org: Slack/GitHub/Jira (arch §6).
var allowList = map[workspace.Type]map[string][]string{
	workspace.TypePersonal: {
		"gmail":    {"email_send"},
		"email":    {"email_send"},
		"calendar": {"calendar_create"},
		"whatsapp": {"whatsapp_send"},
	},
	workspace.TypeOrganization: {
		"slack":  {"slack_post"},
		"github": {"github_issue_create"},
		"jira":   {"jira_issue_create"},
	},
}

// SupportsAction reports whether workspace type may invoke connector+action.
func SupportsAction(wsType workspace.Type, connectorKey, action string) bool {
	m, ok := allowList[wsType]
	if !ok {
		return false
	}
	acts, ok := m[connectorKey]
	if !ok {
		return false
	}
	for _, a := range acts {
		if a == action {
			return true
		}
	}
	return false
}

// AllowedToAct returns ErrToolNotAllowedForWorkspace if not supported.
func AllowedToAct(wsType workspace.Type, connectorKey, action string) error {
	if !SupportsAction(wsType, connectorKey, action) {
		return ErrToolNotAllowedForWorkspace
	}
	return nil
}
