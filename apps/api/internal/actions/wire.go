package actions

import (
	"log/slog"

	"company-brain/api/internal/approvals"
	"company-brain/api/internal/connector/providers"
	"company-brain/api/internal/governance/labels"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/workspace"
)

// Wire builds the actions service + handler and registers actions as an
// approval subject, so decisions made in /approvals reach them.
func Wire(pg *postgres.Client, wsSvc *workspace.Service, enforcer *labels.Enforcer, approvalSvc *approvals.Service, conns ConnectionSource, notifications NotificationScheduler, log *slog.Logger) (*Service, *Handler) {
	if log == nil {
		log = slog.Default()
	}
	var roles RoleResolver
	if wsSvc != nil {
		roles = wsSvc
	}
	var labelEnforcer LabelEnforcer
	if enforcer != nil {
		labelEnforcer = enforcer
	}
	var gw ApprovalGateway
	if approvalSvc != nil {
		gw = approvalSvc
	}
	svc := NewService(NewPGRepository(pg.Pool), roles, labelEnforcer, NewPGAuditWriter(pg.Pool), gw, log)
	if notifications != nil {
		svc.SetNotifier(NewActionNotificationGate(notifications, log))
	}
	if approvalSvc != nil {
		approvalSvc.Handle(approvals.SubjectAction, svc)
	}

	// Actions execute through the workspace's own connection (fresh adapter,
	// its credentials, opened with the credential cipher) — connections.go.
	svc.SetConnections(conns)
	svc.RegisterConnector("slack", "slack", "Slack", func() ConnectedExecutor { return providers.NewSlackProvider() })
	svc.RegisterConnector("gmail", "gmail", "Gmail", func() ConnectedExecutor { return providers.NewGmailProvider() })
	svc.RegisterConnector("email", "gmail", "Gmail", func() ConnectedExecutor { return providers.NewGmailProvider() })
	svc.RegisterConnector("calendar", "google_calendar", "Google Calendar", func() ConnectedExecutor { return providers.NewGoogleCalendarProvider() })
	svc.RegisterConnector("github", "github", "GitHub", func() ConnectedExecutor { return providers.NewGitHubProvider() })
	svc.RegisterConnector("jira", "jira", "Jira", func() ConnectedExecutor { return providers.NewJiraProvider() })

	return svc, NewHandler(svc, wsSvc)
}
