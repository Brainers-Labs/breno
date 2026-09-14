package actions

import (
	"log/slog"

	"company-brain/api/internal/attention"
	"company-brain/api/internal/connector/providers"
	"company-brain/api/internal/governance/labels"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/workspace"
)

// Wire builds actions service + handler in one call to keep bootstrap thin.
func Wire(pg *postgres.Client, wsSvc *workspace.Service, enforcer *labels.Enforcer, notifications NotificationScheduler, log *slog.Logger) (*Service, *Handler) {
	if log == nil {
		log = slog.Default()
	}
	repo := NewPGRepository(pg.Pool)
	audit := NewPGAuditWriter(pg.Pool)
	var membership MembershipChecker
	var wsReader WorkspaceReader
	if wsSvc != nil {
		membership = wsSvc
		wsReader = wsSvc
	}
	var labelEnforcer LabelEnforcer
	if enforcer != nil {
		labelEnforcer = enforcer
	}
	scorer := attention.NewRuleScorer()
	var gate WorkflowGate
	if notifications != nil {
		gate = NewActionNotificationGate(notifications, log)
	}
	svc := NewService(repo, membership, wsReader, labelEnforcer, audit, gate, scorer, log)

	// Register executors for allow-listed connectors
	svc.RegisterExecutor("slack", providers.NewSlackProvider())
	gmailExec := providers.NewGmailProvider()
	svc.RegisterExecutor("gmail", gmailExec)
	svc.RegisterExecutor("email", gmailExec)
	svc.RegisterExecutor("calendar", providers.NewGoogleCalendarProvider())
	svc.RegisterExecutor("github", providers.NewGitHubProvider())
	svc.RegisterExecutor("jira", providers.NewJiraProvider())

	return svc, NewHandler(svc, wsSvc)
}
