package attention

import (
	"log/slog"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/workspace"
)

// Config holds wiring for the attention engine.
type Config struct {
	PG            *postgres.Client
	Log           *slog.Logger
	Notifications ScheduledNotificationScheduler
	WorkflowGate  WorkflowGate
}

// Wire builds the attention engine in one call to keep bootstrap thin.
func Wire(cfg Config, wsSvc *workspace.Service) *Engine {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	scorer := NewRuleScorer()
	var membership MembershipChecker
	if wsSvc != nil {
		membership = wsSvc
	}
	engine := NewEngine(scorer, membership, cfg.Log)
	if cfg.Notifications != nil {
		engine.SetNotificationSink(NewNotificationSinkAdapter(cfg.Notifications))
	}
	if cfg.WorkflowGate != nil {
		engine.SetWorkflowGate(cfg.WorkflowGate)
	}
	return engine
}
