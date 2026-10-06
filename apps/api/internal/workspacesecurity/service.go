// Package workspacesecurity serves Settings → Security: data retention and
// legal hold, two-factor authentication (personal enrollment and the
// workspace-wide requirement), active sessions with revoke, and scheduling
// (or undoing) the workspace's deletion. Enforcement lives server-side: the
// auth middleware refuses revoked sessions, members without MFA in a
// workspace that requires it, and every request into a workspace scheduled
// for deletion; the sweepers here apply retention and purge deleted
// workspaces.
package workspacesecurity

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/governance/actionpolicy"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/security"
	"company-brain/api/internal/shared/httpx"

	"github.com/google/uuid"
)

// DeletionGrace is how long a deleted workspace can still be restored.
const DeletionGrace = 7 * 24 * time.Hour

// Service implements the security settings.
type Service struct {
	pool   httpx.Pool
	cipher *security.Cipher
	audit  *httpx.Audit
	log    *slog.Logger
	now    func() time.Time
}

func NewService(pool httpx.Pool, cipher *security.Cipher, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{pool: pool, cipher: cipher, audit: httpx.NewAudit(pool), log: log, now: time.Now}
}

// Settings is the workspace's security posture as the caller sees it.
type Settings struct {
	WorkspaceName        string     `json:"workspace_name"`
	RetentionDays        int        `json:"retention_days"`
	LegalHold            bool       `json:"legal_hold"`
	RequireMFA           bool       `json:"require_mfa"`
	DeletionScheduledFor *time.Time `json:"deletion_scheduled_for,omitempty"`
	MyMFAEnabled         bool       `json:"my_mfa_enabled"`
	CanManage            bool       `json:"can_manage"`
	IsOwner              bool       `json:"is_owner"`
	Role                 string     `json:"role"`
}

func (s *Service) Settings(ctx context.Context, a httpx.Actor) (*Settings, error) {
	var out Settings
	err := s.pool.QueryRow(ctx, `SELECT o.name, o.retention_days, o.legal_hold, o.require_mfa, o.deletion_scheduled_for,
		       COALESCE((SELECT mfa_enabled_at IS NOT NULL FROM users WHERE id = $2), FALSE)
		FROM organizations o WHERE o.id = $1`, a.OrgID, a.UserID).
		Scan(&out.WorkspaceName, &out.RetentionDays, &out.LegalHold, &out.RequireMFA, &out.DeletionScheduledFor, &out.MyMFAEnabled)
	if err != nil {
		return nil, err
	}
	out.CanManage, out.IsOwner, out.Role = a.IsManager(), a.IsOwner(), a.Role
	return &out, nil
}

// allowedRetention are the retention windows offered (0 = keep forever).
var allowedRetention = map[int]bool{0: true, 30: true, 90: true, 180: true, 365: true, 730: true}

// UpdateRetention sets how long chats and run history are kept, and the
// legal hold that pauses every deletion. Managers only.
func (s *Service) UpdateRetention(ctx context.Context, a httpx.Actor, days int, hold bool) (*Settings, error) {
	if !a.IsManager() {
		return nil, httpx.Forbidden("only owners, super admins and admins can change retention")
	}
	if !allowedRetention[days] {
		return nil, httpx.Invalid("retention must be one of 30, 90, 180, 365 or 730 days, or 0 to keep forever")
	}
	if _, err := s.pool.Exec(ctx, `UPDATE organizations SET retention_days = $2, legal_hold = $3, updated_at = NOW() WHERE id = $1`, a.OrgID, days, hold); err != nil {
		return nil, err
	}
	s.audit.Write(ctx, a.OrgID, a.UserID, "security.retention_updated", "workspace", a.OrgID.String(), map[string]any{"retention_days": days, "legal_hold": hold})
	return s.Settings(ctx, a)
}

// SetRequireMFA turns the workspace-wide two-factor requirement on or off.
// Owner or super admin only, and only once they use it themselves — so the
// person flipping the switch can never lock themselves out.
func (s *Service) SetRequireMFA(ctx context.Context, a httpx.Actor, on bool) (*Settings, error) {
	if a.Role != actionpolicy.RoleOwner && a.Role != actionpolicy.RoleSuperAdmin {
		return nil, httpx.Forbidden("only the owner or a super admin can require two-factor authentication")
	}
	if on {
		var enabled bool
		if err := s.pool.QueryRow(ctx, `SELECT mfa_enabled_at IS NOT NULL FROM users WHERE id = $1`, a.UserID).Scan(&enabled); err != nil {
			return nil, err
		}
		if !enabled {
			return nil, httpx.Invalid("set up two-factor authentication for yourself first")
		}
	}
	if _, err := s.pool.Exec(ctx, `UPDATE organizations SET require_mfa = $2, updated_at = NOW() WHERE id = $1`, a.OrgID, on); err != nil {
		return nil, err
	}
	s.audit.Write(ctx, a.OrgID, a.UserID, "security.mfa_requirement_changed", "workspace", a.OrgID.String(), map[string]any{"require_mfa": on})
	return s.Settings(ctx, a)
}

/* ---------------------------------------------------------------- sessions */

// Session is one signed-in device of the caller.
type Session struct {
	ID           uuid.UUID `json:"id"`
	Browser      string    `json:"browser"`
	OS           string    `json:"os"`
	IP           string    `json:"ip"`
	Country      string    `json:"country"`
	LastActivity time.Time `json:"last_activity"`
	CreatedAt    time.Time `json:"created_at"`
	Current      bool      `json:"current"`
}

// Sessions lists the caller's live sessions, newest activity first.
func (s *Service) Sessions(ctx context.Context, a httpx.Actor) ([]Session, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, COALESCE(browser,''), COALESCE(operating_system,''), COALESCE(ip_address,''),
		       COALESCE(country,''), last_activity, created_at
		FROM sessions WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > NOW()
		ORDER BY last_activity DESC LIMIT 50`, a.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		var x Session
		if err := rows.Scan(&x.ID, &x.Browser, &x.OS, &x.IP, &x.Country, &x.LastActivity, &x.CreatedAt); err != nil {
			return nil, err
		}
		x.Current = x.ID == a.SessionID
		out = append(out, x)
	}
	return out, rows.Err()
}

// RevokeSession signs one of the caller's sessions out; its access token
// stops working on its next request and it can't be refreshed.
func (s *Service) RevokeSession(ctx context.Context, a httpx.Actor, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `UPDATE sessions SET revoked_at = NOW() WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL`, id, a.UserID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("session")
	}
	s.audit.Write(ctx, a.OrgID, a.UserID, "security.session_revoked", "session", id.String(), nil)
	return nil
}

/* --------------------------------------------------------------------- MFA */

// MFAStatus is the caller's two-factor state.
type MFAStatus struct {
	Enabled           bool       `json:"enabled"`
	EnabledAt         *time.Time `json:"enabled_at,omitempty"`
	RecoveryCodesLeft int        `json:"recovery_codes_left"`
	Pending           bool       `json:"pending"`
}

func (s *Service) MFAStatus(ctx context.Context, a httpx.Actor) (*MFAStatus, error) {
	var st MFAStatus
	var pending []byte
	err := s.pool.QueryRow(ctx, `SELECT mfa_enabled_at, COALESCE(array_length(mfa_recovery_hashes, 1), 0), mfa_pending_secret_enc FROM users WHERE id = $1`, a.UserID).
		Scan(&st.EnabledAt, &st.RecoveryCodesLeft, &pending)
	if err != nil {
		return nil, err
	}
	st.Enabled, st.Pending = st.EnabledAt != nil, len(pending) > 0
	return &st, nil
}

// MFASetup is what an authenticator app needs to enroll.
type MFASetup struct {
	Secret     string `json:"secret"`
	OTPAuthURL string `json:"otpauth_url"`
}

func (s *Service) requireCipher() error {
	if s.cipher == nil {
		return httpx.Unavailable("two-factor authentication needs CREDENTIAL_ENCRYPTION_KEY to be configured on the server")
	}
	return nil
}

// BeginMFA generates a fresh secret, kept pending until a code confirms it.
func (s *Service) BeginMFA(ctx context.Context, a httpx.Actor) (*MFASetup, error) {
	if err := s.requireCipher(); err != nil {
		return nil, err
	}
	var email string
	var enabled bool
	if err := s.pool.QueryRow(ctx, `SELECT email, mfa_enabled_at IS NOT NULL FROM users WHERE id = $1`, a.UserID).Scan(&email, &enabled); err != nil {
		return nil, err
	}
	if enabled {
		return nil, httpx.Conflict("two-factor authentication is already on — turn it off first to re-enroll")
	}
	secret, err := security.NewTOTPSecret()
	if err != nil {
		return nil, err
	}
	enc, err := s.cipher.EncryptString(secret)
	if err != nil {
		return nil, err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE users SET mfa_pending_secret_enc = $2 WHERE id = $1`, a.UserID, enc); err != nil {
		return nil, err
	}
	return &MFASetup{Secret: secret, OTPAuthURL: security.TOTPURL("Breno", email, secret)}, nil
}

// EnableMFA confirms the pending secret with a code from the app and
// returns one-time recovery codes (shown once).
func (s *Service) EnableMFA(ctx context.Context, a httpx.Actor, code string) ([]string, error) {
	if err := s.requireCipher(); err != nil {
		return nil, err
	}
	var pending []byte
	if err := s.pool.QueryRow(ctx, `SELECT mfa_pending_secret_enc FROM users WHERE id = $1`, a.UserID).Scan(&pending); err != nil {
		return nil, err
	}
	if len(pending) == 0 {
		return nil, httpx.Invalid("start setup first")
	}
	secret, err := s.cipher.DecryptString(pending)
	if err != nil {
		return nil, err
	}
	if !security.VerifyTOTP(secret, code, s.now()) {
		return nil, httpx.Invalid("that code didn't match — check your authenticator app's clock and try the newest code")
	}
	codes, hashes, err := security.NewRecoveryCodes(8)
	if err != nil {
		return nil, err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE users SET mfa_secret_enc = mfa_pending_secret_enc, mfa_pending_secret_enc = NULL,
		mfa_enabled_at = NOW(), mfa_recovery_hashes = $2 WHERE id = $1`, a.UserID, hashes); err != nil {
		return nil, err
	}
	s.audit.Write(ctx, a.OrgID, a.UserID, "security.mfa_enabled", "user", a.UserID.String(), nil)
	return codes, nil
}

// DisableMFA turns two-factor off after a valid code or recovery code.
func (s *Service) DisableMFA(ctx context.Context, a httpx.Actor, code string) error {
	if err := s.requireCipher(); err != nil {
		return err
	}
	ok, err := s.CheckCode(ctx, a.UserID, code)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.Invalid("that code didn't match")
	}
	if _, err := s.pool.Exec(ctx, `UPDATE users SET mfa_secret_enc = NULL, mfa_pending_secret_enc = NULL, mfa_enabled_at = NULL,
		mfa_recovery_hashes = '{}' WHERE id = $1`, a.UserID); err != nil {
		return err
	}
	s.audit.Write(ctx, a.OrgID, a.UserID, "security.mfa_disabled", "user", a.UserID.String(), nil)
	return nil
}

// CheckCode verifies a TOTP code, or consumes a recovery code.
func (s *Service) CheckCode(ctx context.Context, userID uuid.UUID, code string) (bool, error) {
	var enc []byte
	var hashes []string
	if err := s.pool.QueryRow(ctx, `SELECT mfa_secret_enc, mfa_recovery_hashes FROM users WHERE id = $1`, userID).Scan(&enc, &hashes); err != nil {
		return false, err
	}
	if len(enc) == 0 || s.cipher == nil {
		return false, nil
	}
	secret, err := s.cipher.DecryptString(enc)
	if err != nil {
		return false, err
	}
	if security.VerifyTOTP(secret, code, s.now()) {
		return true, nil
	}
	h := security.HashRecoveryCode(code)
	for _, x := range hashes {
		if x == h {
			tag, err := s.pool.Exec(ctx, `UPDATE users SET mfa_recovery_hashes = array_remove(mfa_recovery_hashes, $2) WHERE id = $1 AND $2 = ANY(mfa_recovery_hashes)`, userID, h)
			return err == nil && tag.RowsAffected() == 1, err
		}
	}
	return false, nil
}

/* ------------------------------------------------------- workspace deletion */

// ScheduleDeletion stops access to the workspace now and erases it after
// DeletionGrace. Owner only; confirm must be the workspace's exact name.
func (s *Service) ScheduleDeletion(ctx context.Context, a httpx.Actor, confirm string) (*Settings, error) {
	if !a.IsOwner() {
		return nil, httpx.Forbidden("only the workspace owner can delete the workspace")
	}
	var name string
	if err := s.pool.QueryRow(ctx, `SELECT name FROM organizations WHERE id = $1`, a.OrgID).Scan(&name); err != nil {
		return nil, err
	}
	if strings.TrimSpace(confirm) != name {
		return nil, httpx.Invalid("type the workspace name exactly to confirm")
	}
	when := s.now().Add(DeletionGrace)
	if _, err := s.pool.Exec(ctx, `UPDATE organizations SET deletion_scheduled_for = $2, deletion_requested_by = $3, updated_at = NOW()
		WHERE id = $1 AND deletion_scheduled_for IS NULL`, a.OrgID, when, a.UserID); err != nil {
		return nil, err
	}
	// Access stops now, including external MCP / extension tokens. They stay
	// revoked if the owner restores the workspace — members mint new ones.
	if _, err := s.pool.Exec(ctx, platform.RevokeOrgTokensSQL, a.OrgID); err != nil {
		return nil, err
	}
	s.audit.Write(ctx, a.OrgID, a.UserID, "security.workspace_deletion_scheduled", "workspace", a.OrgID.String(), map[string]any{"erase_after": when})
	return s.Settings(ctx, a)
}

// RestoreWorkspace cancels a scheduled deletion. Owner only.
func (s *Service) RestoreWorkspace(ctx context.Context, a httpx.Actor) (*Settings, error) {
	if !a.IsOwner() {
		return nil, httpx.Forbidden("only the workspace owner can restore the workspace")
	}
	if _, err := s.pool.Exec(ctx, `UPDATE organizations SET deletion_scheduled_for = NULL, deletion_requested_by = NULL, updated_at = NOW() WHERE id = $1`, a.OrgID); err != nil {
		return nil, err
	}
	s.audit.Write(ctx, a.OrgID, a.UserID, "security.workspace_restored", "workspace", a.OrgID.String(), nil)
	return s.Settings(ctx, a)
}

/* ---------------------------------------------------------------- sweepers */

// ApplyRetention deletes chats, agent runs, routine runs and notifications
// older than each workspace's retention window — never while a legal hold
// is on. Knowledge, memory and the audit trail are not affected.
func (s *Service) ApplyRetention(ctx context.Context) {
	rows, err := s.pool.Query(ctx, `SELECT id, retention_days FROM organizations
		WHERE retention_days > 0 AND NOT legal_hold AND deleted_at IS NULL AND deletion_scheduled_for IS NULL`)
	if err != nil {
		s.log.Warn("retention: list workspaces", "error", err)
		return
	}
	type org struct {
		id   uuid.UUID
		days int
	}
	var orgs []org
	for rows.Next() {
		var o org
		if rows.Scan(&o.id, &o.days) == nil {
			orgs = append(orgs, o)
		}
	}
	rows.Close()
	for _, o := range orgs {
		cutoff := s.now().Add(-time.Duration(o.days) * 24 * time.Hour)
		octx := postgres.WithOrgID(ctx, o.id)
		total := int64(0)
		for _, q := range []string{
			`DELETE FROM search_history WHERE org_id = $1 AND created_at < $2`,
			`DELETE FROM agent_tasks WHERE org_id = $1 AND created_at < $2 AND status IN ('succeeded', 'failed', 'cancelled')`,
			`DELETE FROM routine_runs WHERE org_id = $1 AND created_at < $2 AND status IN ('succeeded', 'failed', 'skipped')`,
		} {
			tag, err := s.pool.Exec(octx, q, o.id, cutoff)
			if err != nil {
				s.log.Warn("retention: delete", "org", o.id, "error", err)
				continue
			}
			total += tag.RowsAffected()
		}
		if total > 0 {
			s.audit.Write(octx, o.id, uuid.Nil, "security.retention_applied", "workspace", o.id.String(), map[string]any{"deleted_rows": total, "cutoff": cutoff})
		}
	}
}

// PurgeDeleted erases workspaces whose restore window has passed. The
// organization row goes, and with it every row that references it.
func (s *Service) PurgeDeleted(ctx context.Context) {
	rows, err := s.pool.Query(ctx, `SELECT id FROM organizations WHERE deletion_scheduled_for IS NOT NULL AND deletion_scheduled_for < NOW()`)
	if err != nil {
		s.log.Warn("purge: list workspaces", "error", err)
		return
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		octx := postgres.WithOrgID(ctx, id)
		if _, err := s.pool.Exec(octx, `DELETE FROM organizations WHERE id = $1`, id); err != nil {
			// A table without ON DELETE CASCADE still references it: end
			// every membership and hide the workspace so nobody can reach
			// it, and keep retrying the hard delete on later sweeps.
			s.log.Warn("purge: hard delete failed, soft-deleting", "org", id, "error", err)
			_, _ = s.pool.Exec(octx, `UPDATE organization_members SET deleted_at = NOW() WHERE org_id = $1 AND deleted_at IS NULL`, id)
			_, _ = s.pool.Exec(octx, `UPDATE organizations SET deleted_at = COALESCE(deleted_at, NOW()) WHERE id = $1`, id)
			_, _ = s.pool.Exec(octx, platform.RevokeOrgTokensSQL, id)
			continue
		}
		s.log.Info("purge: workspace erased", "org", id)
	}
}

// Leader gates the sweep to one replica (cluster.Leader).
type Leader interface {
	DoIfLeader(ctx context.Context, key int64, fn func())
}

// Run sweeps retention and deletions every interval until ctx ends, on the
// replica holding key.
func (s *Service) Run(ctx context.Context, leader Leader, key int64, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		leader.DoIfLeader(ctx, key, func() {
			s.ApplyRetention(ctx)
			s.PurgeDeleted(ctx)
			_, _ = s.pool.Exec(ctx, `DELETE FROM mfa_challenges WHERE expires_at < NOW() - INTERVAL '1 day'`)
		})
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
