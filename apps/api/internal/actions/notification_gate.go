package actions

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	notificationsApp "company-brain/api/internal/application/notifications"
	"company-brain/api/internal/approvals"
	"company-brain/api/internal/governance/actionpolicy"

	"github.com/google/uuid"
)

// NotificationScheduler schedules notifications for actors.
type NotificationScheduler interface {
	Schedule(ctx context.Context, orgID, userID uuid.UUID, title, message string, dueAt time.Time) (*notificationsApp.ScheduledNotification, error)
}

// ActionNotificationGate tells the person behind an agent's proposal that it
// is waiting in the approvals inbox. (A person's own action needs no nudge —
// they just asked for it.)
type ActionNotificationGate struct {
	scheduler NotificationScheduler
	log       *slog.Logger
}

func NewActionNotificationGate(scheduler NotificationScheduler, log *slog.Logger) *ActionNotificationGate {
	if log == nil {
		log = slog.Default()
	}
	return &ActionNotificationGate{scheduler: scheduler, log: log}
}

func (g *ActionNotificationGate) ApprovalNeeded(ctx context.Context, a *Action, ap *approvals.Approval) error {
	if g.scheduler == nil || a.RequestedByKind != actionpolicy.KindAgent {
		return nil
	}
	title := fmt.Sprintf("Approval needed: %s", ap.Title)
	msg := fmt.Sprintf("An agent prepared this %s-risk step and it is waiting in Approvals until %s.",
		ap.Risk, ap.ExpiresAt.UTC().Format("Jan 2, 15:04 MST"))
	if ap.Reason != "" {
		msg += " Why: " + ap.Reason
	}
	_, err := g.scheduler.Schedule(ctx, a.WorkspaceID, a.ActorID, title, msg, time.Now())
	return err
}
