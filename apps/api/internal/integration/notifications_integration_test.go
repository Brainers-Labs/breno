package integration

import (
	"context"
	"testing"
	"time"

	"company-brain/api/internal/application/notifications"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// TestNotifications_ScheduleDeliverAndRead exercises the full lifecycle
// against a live DB: a notification scheduled for the past is picked up by
// DeliverDue, lands in the inbox (ListForUser), counts toward UnreadCount,
// and MarkRead clears it — while a notification scheduled for the future is
// left untouched by DeliverDue.
func TestNotifications_ScheduleDeliverAndRead(t *testing.T) {
	pool := testPool(t)
	client := &postgres.Client{Pool: pool}
	ctx := context.Background()

	orgID := uuid.New()
	userID := uuid.New()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM scheduled_notifications WHERE org_id = $1`, orgID)
		_, _ = pool.Exec(ctx, `DELETE FROM notifications WHERE user_id = $1`, userID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID)
	})
	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1,'Notif Org')`, orgID)
	mustExec(t, context.Background(), pool, `INSERT INTO users (id, email, name, password_hash, status) VALUES ($1,'notif@example.com','Notif User','x','active')`, userID)

	svc := notifications.NewService(client)

	// A due (past) reminder and a not-yet-due (future) one.
	past, err := svc.Schedule(ctx, orgID, userID, "Vet appointment", "Call the vet about the appointment.", time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatalf("Schedule (past): %v", err)
	}
	future, err := svc.Schedule(ctx, orgID, userID, "Future thing", "This should not fire yet.", time.Now().Add(24*time.Hour))
	if err != nil {
		t.Fatalf("Schedule (future): %v", err)
	}
	if past.Status != "pending" || future.Status != "pending" {
		t.Fatalf("expected both scheduled as pending, got past=%s future=%s", past.Status, future.Status)
	}

	delivered, err := svc.DeliverDue(ctx)
	if err != nil {
		t.Fatalf("DeliverDue: %v", err)
	}
	if delivered != 1 {
		t.Fatalf("expected exactly 1 delivery (the past-due one), got %d", delivered)
	}

	list, err := svc.ListForUser(ctx, userID, 10)
	if err != nil {
		t.Fatalf("ListForUser: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected exactly 1 inbox notification after delivery, got %d", len(list))
	}
	if list[0].Title != "Vet appointment" {
		t.Errorf("expected the delivered notification's title, got %q", list[0].Title)
	}
	if list[0].ReadAt != nil {
		t.Error("expected a freshly delivered notification to be unread")
	}

	unread, err := svc.UnreadCount(ctx, userID)
	if err != nil {
		t.Fatalf("UnreadCount: %v", err)
	}
	if unread != 1 {
		t.Fatalf("expected unread count 1, got %d", unread)
	}

	if err := svc.MarkRead(ctx, list[0].ID, userID); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	unreadAfter, err := svc.UnreadCount(ctx, userID)
	if err != nil {
		t.Fatalf("UnreadCount after MarkRead: %v", err)
	}
	if unreadAfter != 0 {
		t.Fatalf("expected unread count 0 after MarkRead, got %d", unreadAfter)
	}

	// The future one must still be untouched — DeliverDue must not have
	// delivered it early.
	var futureStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM scheduled_notifications WHERE id = $1`, future.ID).Scan(&futureStatus); err != nil {
		t.Fatalf("query future status: %v", err)
	}
	if futureStatus != "pending" {
		t.Errorf("expected the future notification to remain pending, got %q", futureStatus)
	}
}

// TestNotifications_MarkReadIsScopedToOwner confirms a user can't mark
// someone else's notification read by guessing its id.
func TestNotifications_MarkReadIsScopedToOwner(t *testing.T) {
	pool := testPool(t)
	client := &postgres.Client{Pool: pool}
	ctx := context.Background()

	orgID := uuid.New()
	ownerID := uuid.New()
	strangerID := uuid.New()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM notifications WHERE user_id IN ($1,$2)`, ownerID, strangerID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2)`, ownerID, strangerID)
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID)
	})
	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1,'Notif Org 2')`, orgID)
	mustExec(t, context.Background(), pool, `INSERT INTO users (id, email, name, password_hash, status) VALUES ($1,'owner@example.com','Owner','x','active')`, ownerID)
	mustExec(t, context.Background(), pool, `INSERT INTO users (id, email, name, password_hash, status) VALUES ($1,'stranger@example.com','Stranger','x','active')`, strangerID)

	svc := notifications.NewService(client)
	if _, err := svc.Schedule(ctx, orgID, ownerID, "Owner's reminder", "body", time.Now().Add(-time.Minute)); err != nil {
		t.Fatalf("Schedule: %v", err)
	}
	if _, err := svc.DeliverDue(ctx); err != nil {
		t.Fatalf("DeliverDue: %v", err)
	}

	list, err := svc.ListForUser(ctx, ownerID, 10)
	if err != nil || len(list) != 1 {
		t.Fatalf("expected the owner to have exactly 1 notification, got %d err=%v", len(list), err)
	}

	// The stranger attempts to mark the owner's notification read.
	if err := svc.MarkRead(ctx, list[0].ID, strangerID); err != nil {
		t.Fatalf("MarkRead should not error even when it matches nothing: %v", err)
	}
	stillUnread, err := svc.UnreadCount(ctx, ownerID)
	if err != nil {
		t.Fatalf("UnreadCount: %v", err)
	}
	if stillUnread != 1 {
		t.Errorf("expected the owner's notification to remain unread after a stranger's MarkRead attempt, got unread=%d", stillUnread)
	}
}
