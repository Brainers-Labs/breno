// Package push sends mobile push notifications (APNs for iOS, FCM for
// Android) and holds the device-token registry they're addressed to. Both
// senders are optional: with no Apple/Firebase credentials configured,
// SendToUser is a no-op (0 delivered, no error) rather than failing — the
// registry and every caller of SendToUser behave identically whether or not
// push is actually configured, matching how every other optional
// integration in this codebase degrades (SetWhatsAppSender, SetTranscriber).
package push

import (
	"context"
	"log/slog"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Platform string

const (
	PlatformIOS     Platform = "ios"
	PlatformAndroid Platform = "android"
)

func (p Platform) Valid() bool { return p == PlatformIOS || p == PlatformAndroid }

// Notification is provider-agnostic; each sender maps it to its own wire
// format.
type Notification struct {
	Title string
	Body  string
	// Data rides alongside the alert (e.g. {"type": "approval"}) so the app
	// can deep-link on tap.
	Data map[string]string
}

type sender interface {
	send(ctx context.Context, deviceToken string, n Notification) error
}

// Config holds the Apple/Firebase credentials. Every field is optional:
// leaving APNs's or FCM's fields empty just means that platform's devices
// never receive a push (registration and every other feature keep working).
type Config struct {
	APNSKeyID         string
	APNSTeamID        string
	APNSBundleID      string
	APNSPrivateKeyPEM []byte // contents of the .p8 file
	APNSSandbox       bool

	FCMProjectID          string
	FCMServiceAccountJSON []byte
}

type Service struct {
	pool *pgxpool.Pool
	apns sender // nil when APNs isn't configured
	fcm  sender // nil when FCM isn't configured
	log  *slog.Logger
}

func NewService(pool *pgxpool.Pool, cfg Config, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	s := &Service{pool: pool, log: log}
	if len(cfg.APNSPrivateKeyPEM) > 0 && cfg.APNSKeyID != "" && cfg.APNSTeamID != "" && cfg.APNSBundleID != "" {
		a, err := newAPNSSender(cfg)
		if err != nil {
			log.Error("push: APNs not started", "error", err)
		} else {
			s.apns = a
			log.Info("push: APNs configured", "sandbox", cfg.APNSSandbox)
		}
	}
	if len(cfg.FCMServiceAccountJSON) > 0 && cfg.FCMProjectID != "" {
		f, err := newFCMSender(context.Background(), cfg)
		if err != nil {
			log.Error("push: FCM not started", "error", err)
		} else {
			s.fcm = f
			log.Info("push: FCM configured")
		}
	}
	return s
}

// RegisterDevice upserts by token: the common case is the same install
// re-registering on every app launch (last_seen_at refreshes), and a token
// that moved to a different account (reinstall, account switch) is
// reassigned to whoever registered it most recently — its previous owner's
// app no longer holds that token to send from once they've signed out.
func (s *Service) RegisterDevice(ctx context.Context, userID uuid.UUID, platform Platform, token string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO device_tokens (user_id, platform, token)
		VALUES ($1, $2, $3)
		ON CONFLICT (token) DO UPDATE SET user_id = $1, platform = $2, last_seen_at = now()`,
		userID, string(platform), token)
	return err
}

// UnregisterDevice removes one token, scoped to the caller — never lets a
// user unregister someone else's device by guessing a token.
func (s *Service) UnregisterDevice(ctx context.Context, userID uuid.UUID, token string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM device_tokens WHERE user_id = $1 AND token = $2`, userID, token)
	return err
}

type deviceRow struct {
	platform Platform
	token    string
}

// SendToUser sends to every device registered for a user, best-effort per
// device (an expired or invalid token on one device must never block the
// others). Returns how many sends actually succeeded; (0, nil) is the normal
// outcome when push isn't configured or the user has no registered devices,
// not an error.
func (s *Service) SendToUser(ctx context.Context, userID uuid.UUID, n Notification) (int, error) {
	if s.apns == nil && s.fcm == nil {
		return 0, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT platform, token FROM device_tokens WHERE user_id = $1`, userID)
	if err != nil {
		return 0, err
	}
	var devices []deviceRow
	for rows.Next() {
		var d deviceRow
		var platform string
		if scanErr := rows.Scan(&platform, &d.token); scanErr == nil {
			d.platform = Platform(platform)
			devices = append(devices, d)
		}
	}
	rows.Close()

	sent := 0
	for _, d := range devices {
		var snd sender
		switch d.platform {
		case PlatformIOS:
			snd = s.apns
		case PlatformAndroid:
			snd = s.fcm
		}
		if snd == nil {
			continue
		}
		if err := snd.send(ctx, d.token, n); err != nil {
			s.log.Warn("push: send failed", "platform", d.platform, "error", err)
			continue
		}
		sent++
	}
	return sent, nil
}

// NotifyRequested resolves who can currently decide a newly-requested
// approval (workspace members holding one of its approver roles, plus the
// requester when they're allowed to approve their own request) and pushes
// each of them. Implements approvals.Notifier by structural typing.
func (s *Service) NotifyRequested(ctx context.Context, orgID uuid.UUID, roles []string, requestedBy *uuid.UUID, requesterMayApprove bool, title string) error {
	userIDs, err := s.approversInRoles(ctx, orgID, roles)
	if err != nil {
		return err
	}
	if requesterMayApprove && requestedBy != nil {
		userIDs = append(userIDs, *requestedBy)
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range userIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		if _, sendErr := s.SendToUser(ctx, id, Notification{Title: title, Body: "Tap to review and decide.", Data: map[string]string{"type": "approval"}}); sendErr != nil {
			s.log.Warn("push: approval notify failed", "user_id", id, "error", sendErr)
		}
	}
	return nil
}

func (s *Service) approversInRoles(ctx context.Context, orgID uuid.UUID, roles []string) ([]uuid.UUID, error) {
	if len(roles) == 0 {
		return nil, nil
	}
	// A super admin holds every authority an admin does.
	if slices.Contains(roles, "admin") && !slices.Contains(roles, "super_admin") {
		roles = append(slices.Clone(roles), "super_admin")
	}
	rows, err := s.pool.Query(ctx, `
		SELECT user_id FROM organization_members
		WHERE org_id = $1 AND role = ANY($2) AND deleted_at IS NULL`, orgID, roles)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if scanErr := rows.Scan(&id); scanErr == nil {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// NotifierWithPush wraps an existing single-user in-app Notifier (routines'
// PGNotifier today; anything with the same shape tomorrow) so it also
// best-effort pushes. The in-app write stays the source of truth — a push
// failure is logged, never surfaced as the wrapped notifier's own error.
type NotifierWithPush struct {
	Inner interface {
		Notify(ctx context.Context, orgID, userID uuid.UUID, title, message string) error
	}
	Push *Service
}

func (w *NotifierWithPush) Notify(ctx context.Context, orgID, userID uuid.UUID, title, message string) error {
	err := w.Inner.Notify(ctx, orgID, userID, title, message)
	if w.Push != nil {
		if _, pushErr := w.Push.SendToUser(ctx, userID, Notification{Title: title, Body: message}); pushErr != nil {
			w.Push.log.Warn("push: notify failed", "user_id", userID, "error", pushErr)
		}
	}
	return err
}
