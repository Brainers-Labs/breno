package attention

import (
	"context"
	"time"

	notificationsApp "company-brain/api/internal/application/notifications"

	"github.com/google/uuid"
)

// ScheduledNotificationScheduler defines the subset of notification scheduling required.
type ScheduledNotificationScheduler interface {
	Schedule(ctx context.Context, orgID, userID uuid.UUID, title, message string, dueAt time.Time) (*notificationsApp.ScheduledNotification, error)
}

// NotificationSinkAdapter adapts notifications.Service to attention.NotificationSink.
type NotificationSinkAdapter struct {
	scheduler ScheduledNotificationScheduler
}

// NewNotificationSinkAdapter creates an adapter for attention.NotificationSink.
func NewNotificationSinkAdapter(scheduler ScheduledNotificationScheduler) *NotificationSinkAdapter {
	return &NotificationSinkAdapter{scheduler: scheduler}
}

// Schedule satisfies attention.NotificationSink by scheduling an immediate notification.
func (a *NotificationSinkAdapter) Schedule(ctx context.Context, workspaceID, userID uuid.UUID, title, message string) error {
	if a.scheduler == nil {
		return nil
	}
	_, err := a.scheduler.Schedule(ctx, workspaceID, userID, title, message, time.Now())
	return err
}
