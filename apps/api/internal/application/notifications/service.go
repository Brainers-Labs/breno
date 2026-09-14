// Package notifications implements scheduled reminders: a user (or an
// agent, on their behalf) asks to be notified of something at a specific
// future date/time. Service.Schedule persists the not-yet-due half;
// Service.DeliverDue (called from a background scheduler, not per-request)
// finds rows whose time has come and delivers them into the existing
// `notifications` inbox table (migration 008 — previously dormant, nothing
// ever inserted into it) plus, best-effort, WhatsApp if the org has one
// linked.
package notifications

import (
	"context"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

type ScheduledNotification struct {
	ID        uuid.UUID `json:"id"`
	OrgID     uuid.UUID `json:"org_id"`
	UserID    uuid.UUID `json:"user_id"`
	Title     string    `json:"title"`
	Message   string    `json:"message"`
	DueAt     time.Time `json:"due_at"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at,omitempty"`
}

type Notification struct {
	ID        uuid.UUID  `json:"id"`
	Title     string     `json:"title"`
	Message   string     `json:"message"`
	ReadAt    *time.Time `json:"read_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

// WhatsAppSender lets DeliverDue best-effort send a due notification over
// WhatsApp too, when the org has a verified linked number. Narrow interface
// so this package doesn't import the whatsapp application package directly
// (WhatsApp delivery is optional and per-deployment; this package must work
// with it entirely unset).
type WhatsAppSender interface {
	SendToOrg(ctx context.Context, orgID uuid.UUID, text string) error
}

type Service struct {
	pg       *postgres.Client
	whatsapp WhatsAppSender
}

func NewService(pg *postgres.Client) *Service {
	return &Service{pg: pg}
}

// SetWhatsAppSender wires the optional WhatsApp delivery channel — mirrors
// every other optional-integration setter in this codebase (SetTranscriber,
// SetClient, etc.): safe to never call, DeliverDue just skips that channel.
func (s *Service) SetWhatsAppSender(w WhatsAppSender) { s.whatsapp = w }

// Schedule persists a not-yet-due notification. A dueAt already in the past
// is accepted, not rejected — the scheduler's next tick delivers it right
// away, which is the sensible behavior for "notify me about something that
// was already due" rather than a confusing validation error.
func (s *Service) Schedule(ctx context.Context, orgID, userID uuid.UUID, title, message string, dueAt time.Time) (*ScheduledNotification, error) {
	n := &ScheduledNotification{ID: uuid.New(), OrgID: orgID, UserID: userID, Title: title, Message: message, DueAt: dueAt, Status: "pending"}
	_, err := s.pg.Pool.Exec(ctx, `
		INSERT INTO scheduled_notifications (id, org_id, user_id, title, message, due_at, status)
		VALUES ($1,$2,$3,$4,$5,$6,'pending')`,
		n.ID, n.OrgID, n.UserID, n.Title, n.Message, n.DueAt)
	if err != nil {
		return nil, err
	}
	return n, nil
}

type dueNotification struct {
	id      uuid.UUID
	orgID   uuid.UUID
	userID  uuid.UUID
	title   string
	message string
}

// DeliverDue finds every pending notification whose due_at has passed
// (capped at 200 per call — this runs from a single periodic scheduler
// tick, not per-request, so an unbounded backlog can't stall a single
// invocation), delivers each into the inbox table and, best-effort, over
// WhatsApp, then marks it delivered. A per-row delivery failure is skipped
// (left pending for the next tick) rather than failing the whole batch.
// Returns how many were actually delivered.
func (s *Service) DeliverDue(ctx context.Context) (int, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT id, org_id, user_id, title, message
		FROM scheduled_notifications
		WHERE status = 'pending' AND due_at <= now()
		ORDER BY due_at
		LIMIT 200`)
	if err != nil {
		return 0, err
	}
	var items []dueNotification
	for rows.Next() {
		var d dueNotification
		if scanErr := rows.Scan(&d.id, &d.orgID, &d.userID, &d.title, &d.message); scanErr == nil {
			items = append(items, d)
		}
	}
	rows.Close()

	delivered := 0
	for _, d := range items {
		if _, err := s.pg.Pool.Exec(ctx,
			`INSERT INTO notifications (user_id, title, message) VALUES ($1,$2,$3)`,
			d.userID, d.title, d.message); err != nil {
			continue
		}
		if s.whatsapp != nil {
			_ = s.whatsapp.SendToOrg(ctx, d.orgID, d.title+": "+d.message)
		}
		if _, err := s.pg.Pool.Exec(ctx,
			`UPDATE scheduled_notifications SET status='delivered', delivered_at=now() WHERE id=$1`, d.id); err == nil {
			delivered++
		}
	}
	return delivered, nil
}

// ListForUser returns a user's inbox notifications, most recent first.
func (s *Service) ListForUser(ctx context.Context, userID uuid.UUID, limit int) ([]Notification, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT id, title, message, read_at, created_at
		FROM notifications WHERE user_id = $1
		ORDER BY created_at DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Notification
	for rows.Next() {
		var n Notification
		if scanErr := rows.Scan(&n.ID, &n.Title, &n.Message, &n.ReadAt, &n.CreatedAt); scanErr == nil {
			out = append(out, n)
		}
	}
	return out, nil
}

// UnreadCount is a lighter query than ListForUser for a topbar badge that
// doesn't need the full list.
func (s *Service) UnreadCount(ctx context.Context, userID uuid.UUID) (int, error) {
	var count int
	err := s.pg.Pool.QueryRow(ctx,
		`SELECT count(*) FROM notifications WHERE user_id = $1 AND read_at IS NULL`, userID).Scan(&count)
	return count, err
}

// MarkRead marks one of the caller's own notifications read — scoped to
// user_id so a user can't mark someone else's notification read by guessing
// an id.
func (s *Service) MarkRead(ctx context.Context, id, userID uuid.UUID) error {
	_, err := s.pg.Pool.Exec(ctx,
		`UPDATE notifications SET read_at = now() WHERE id = $1 AND user_id = $2 AND read_at IS NULL`, id, userID)
	return err
}

// MarkAllRead marks every one of the caller's unread notifications read in
// one statement — backs the topbar's "mark all read" action.
func (s *Service) MarkAllRead(ctx context.Context, userID uuid.UUID) error {
	_, err := s.pg.Pool.Exec(ctx,
		`UPDATE notifications SET read_at = now() WHERE user_id = $1 AND read_at IS NULL`, userID)
	return err
}

// ListPendingForUser returns the scheduled reminders that have not yet fired.
func (s *Service) ListPendingForUser(ctx context.Context, userID uuid.UUID) ([]ScheduledNotification, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT id, org_id, user_id, title, message, due_at, status, created_at
		FROM scheduled_notifications
		WHERE user_id = $1 AND status = 'pending'
		ORDER BY due_at ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []ScheduledNotification
	for rows.Next() {
		var n ScheduledNotification
		if err := rows.Scan(&n.ID, &n.OrgID, &n.UserID, &n.Title, &n.Message, &n.DueAt, &n.Status, &n.CreatedAt); err == nil {
			list = append(list, n)
		}
	}
	return list, nil
}

// CancelPending cancels or removes a pending scheduled reminder.
func (s *Service) CancelPending(ctx context.Context, id, userID uuid.UUID) error {
	_, err := s.pg.Pool.Exec(ctx, `
		UPDATE scheduled_notifications SET status = 'cancelled'
		WHERE id = $1 AND user_id = $2 AND status = 'pending'`, id, userID)
	return err
}

// ReschedulePending updates the due_at and optional text of a pending reminder.
func (s *Service) ReschedulePending(ctx context.Context, id, userID uuid.UUID, newDue time.Time, title, message string) error {
	_, err := s.pg.Pool.Exec(ctx, `
		UPDATE scheduled_notifications
		SET due_at = $1, title = COALESCE(NULLIF($2, ''), title), message = COALESCE(NULLIF($3, ''), message)
		WHERE id = $4 AND user_id = $5 AND status = 'pending'`, newDue, title, message, id, userID)
	return err
}

