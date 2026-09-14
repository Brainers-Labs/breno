package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	notificationsApp "company-brain/api/internal/application/notifications"
	"company-brain/api/internal/attention"

	"github.com/google/uuid"
)

// NotificationScheduler schedules notifications for actors.
type NotificationScheduler interface {
	Schedule(ctx context.Context, orgID, userID uuid.UUID, title, message string, dueAt time.Time) (*notificationsApp.ScheduledNotification, error)
}

// ActionNotificationGate implements WorkflowGate by sending urgent notifications to human operators.
type ActionNotificationGate struct {
	scheduler NotificationScheduler
	log       *slog.Logger
}

// NewActionNotificationGate constructs an ActionNotificationGate.
func NewActionNotificationGate(scheduler NotificationScheduler, log *slog.Logger) *ActionNotificationGate {
	if log == nil {
		log = slog.Default()
	}
	return &ActionNotificationGate{
		scheduler: scheduler,
		log:       log,
	}
}

// RequestApproval alerts the actor that an action needs human review before execution.
func (g *ActionNotificationGate) RequestApproval(ctx context.Context, workspaceID, actorID uuid.UUID, event attention.CapturedEvent, decision attention.AutonomyDecision) error {
	title := fmt.Sprintf("Action Approval Required: %s", event.Title)
	if event.Title == "" {
		title = "Action Approval Required"
	}

	meta, _ := json.Marshal(map[string]any{
		"action_id":    event.ID.String(),
		"ladder_level": int(decision.Level),
		"reason":       decision.Reason,
	})

	message := fmt.Sprintf("An autonomous action (%s) requires your approval before proceeding. Details: %s", event.Title, string(meta))

	g.log.Info("requesting human approval via notification gate",
		slog.String("workspace_id", workspaceID.String()),
		slog.String("actor_id", actorID.String()),
		slog.String("event_id", event.ID.String()),
		slog.Int("level", int(decision.Level)),
	)

	if g.scheduler != nil {
		_, err := g.scheduler.Schedule(ctx, workspaceID, actorID, title, message, time.Now())
		return err
	}
	return nil
}
