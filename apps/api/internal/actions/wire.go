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
func Wire(pg *postgres.Client, wsSvc *workspace.Service, enforcer *labels.Enforcer, log *slog.Logger) (*Service, *Handler) {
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
	svc := NewService(repo, membership, wsReader, labelEnforcer, audit, nil, scorer, log)
	slackExec := providers.NewSlackProvider()
	svc.RegisterExecutor("slack", slackExec)
	return svc, NewHandler(svc, wsSvc)
}
