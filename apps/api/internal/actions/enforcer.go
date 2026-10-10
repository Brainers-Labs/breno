package actions

// supportedActions is the catalog of connector actions Breno can execute.
// It is the same for every workspace (one product): whether an action can
// actually run is decided by the connector being connected, the member's
// permissions, sensitivity labels and approval — never by an edition.
var supportedActions = map[string][]string{
	"gmail":    {"email_send"},
	"email":    {"email_send"},
	"calendar": {"calendar_create"},
	"whatsapp": {"whatsapp_send"},
	"slack":    {"slack_post"},
	"github":   {"github_issue_create"},
	"jira":     {"jira_issue_create"},
}

// SupportsAction reports whether connector+action is in the catalog.
func SupportsAction(connectorKey, action string) bool {
	for _, a := range supportedActions[connectorKey] {
		if a == action {
			return true
		}
	}
	return false
}

// AllowedToAct returns ErrToolNotAllowedForWorkspace if the action is not in
// the catalog.
func AllowedToAct(connectorKey, action string) error {
	if !SupportsAction(connectorKey, action) {
		return ErrToolNotAllowedForWorkspace
	}
	return nil
}
