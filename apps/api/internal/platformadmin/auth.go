// Package platformadmin is the internal admin and monitoring portal's backend
// (ADR-020): who the Breno team's administrators are, how they sign in, what
// they are allowed to do, and the cross-workspace read model they look at.
//
// It is deliberately separate from tenant authentication. A platform
// administrator is not a member of any workspace, has no workspace token, and
// is never routed through the tenant RBAC or the row-level security that
// scopes every other request. Their reads come from a read-only database role
// that can see only metadata and aggregates (migration 102), and everything
// they do is written to an append-only audit.
package platformadmin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"company-brain/api/internal/billing"
	"company-brain/api/internal/security"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Roles.
const (
	RoleViewer   = "viewer"   // read-only monitoring
	RoleOperator = "operator" // also support and billing actions
)

const (
	sessionTTL      = 8 * time.Hour
	sessionIdleTTL  = 30 * time.Minute
	challengeTTL    = 10 * time.Minute
	challengeTries  = 5
	maxFailedLogins = 5
	lockFor         = 15 * time.Minute
	minPasswordLen  = 12
	issuer          = "Breno Admin"
)

// Sign-in errors. The first two are deliberately indistinguishable to the caller.
var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrLocked             = errors.New("too many failed attempts: try again later")
	ErrChallenge          = errors.New("this sign-in attempt expired: enter your password again")
	ErrCode               = errors.New("that code did not match")
	ErrNotConfigured      = errors.New("the admin portal is not configured on this server")
	ErrUnauthorized       = errors.New("not signed in")
	ErrForbidden          = errors.New("your role does not allow this")
	ErrWeakPassword       = errors.New("choose a password of at least 12 characters that is not your email")
)

// Admin is a platform administrator as the rest of the package sees them.
type Admin struct {
	ID         uuid.UUID `json:"id"`
	Email      string    `json:"email"`
	Name       string    `json:"name"`
	Role       string    `json:"role"`
	MustChange bool      `json:"must_change_password"`
	MFAEnabled bool      `json:"mfa_enabled"`
}

// IsOperator reports whether the admin may take actions, not just look.
func (a Admin) IsOperator() bool { return a.Role == RoleOperator }

// Session is the credential a signed-in administrator holds.
type Session struct {
	ID        uuid.UUID
	ExpiresAt time.Time
}

// Service holds the portal's logic. `pool` is the read-only platform role's
// pool; `main` is the API's own pool, used only for the few writes that go
// through ordinary workspace-scoped rules (suspension, coin grants).
type Service struct {
	pool   *pgxpool.Pool
	main   *pgxpool.Pool
	cipher *security.Cipher
	// Health is the API's own health handler, asked in process for the dependency picture.
	Health  http.Handler
	hasher  *security.PasswordHasher
	sampler *Sampler
	billing *billing.Service
	dummy   string // a real hash, so an unknown email costs the same time as a wrong password
	log     *slog.Logger
	now     func() time.Time
}

// NewService builds the service. cipher may be nil (no credential key), in
// which case two-factor enrolment is refused rather than stored in clear.
func NewService(platform, main *pgxpool.Pool, cipher *security.Cipher, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	h := security.NewPasswordHasher()
	dummy, _ := h.HashPassword("not-a-real-password")
	return &Service{pool: platform, main: main, cipher: cipher, hasher: h, sampler: NewSampler(), dummy: dummy, log: log, now: time.Now}
}

// SetBilling lets operators grant coins through the same ledger rules as everything else.
func (s *Service) SetBilling(b *billing.Service) { s.billing = b }

// Run starts the minute sampler and returns when ctx ends.
func (s *Service) Run(ctx context.Context) { s.sampler.Run(ctx) }

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func hashToken(t string) string {
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:])
}

type adminRow struct {
	Admin
	hash       string
	secretEnc  []byte
	pendingEnc []byte
	recovery   []string
	failed     int
	lockedTill *time.Time
	disabledAt *time.Time
}

const adminCols = `id, email, name, role, must_change_password, mfa_enabled_at IS NOT NULL,
	password_hash, mfa_secret_enc, mfa_pending_enc, recovery_hashes, failed_logins, locked_until, disabled_at`

func scanAdmin(row pgx.Row) (adminRow, error) {
	var a adminRow
	err := row.Scan(&a.ID, &a.Email, &a.Name, &a.Role, &a.MustChange, &a.MFAEnabled,
		&a.hash, &a.secretEnc, &a.pendingEnc, &a.recovery, &a.failed, &a.lockedTill, &a.disabledAt)
	return a, err
}

func (s *Service) adminByEmail(ctx context.Context, email string) (adminRow, error) {
	return scanAdmin(s.pool.QueryRow(ctx, `SELECT `+adminCols+` FROM platform_admins WHERE lower(email) = lower($1)`, strings.TrimSpace(email)))
}

func (s *Service) adminByID(ctx context.Context, id uuid.UUID) (adminRow, error) {
	return scanAdmin(s.pool.QueryRow(ctx, `SELECT `+adminCols+` FROM platform_admins WHERE id = $1`, id))
}

// Challenge is what the password step returns: enrol a second factor, or give one.
type Challenge struct {
	Token   string `json:"challenge"`
	Purpose string `json:"purpose"` // "mfa" | "enroll"
}

// Login checks the password and returns a challenge. It never returns a session:
// the second factor is not optional.
func (s *Service) Login(ctx context.Context, email, password, ip, ua string) (Challenge, error) {
	a, err := s.adminByEmail(ctx, email)
	if err != nil {
		// spend the same time as a real check, so a missing account is not obvious
		s.hasher.CheckPasswordHash(password, s.dummy)
		s.Audit(ctx, AuditEntry{AdminEmail: strings.TrimSpace(email), Action: "login", Outcome: "failed", IP: ip, Detail: map[string]any{"reason": "unknown account"}})
		return Challenge{}, ErrInvalidCredentials
	}
	now := s.now()
	if a.disabledAt != nil || (a.lockedTill != nil && a.lockedTill.After(now)) {
		s.Audit(ctx, AuditEntry{AdminID: &a.ID, AdminEmail: a.Email, Action: "login", Outcome: "refused", IP: ip, Detail: map[string]any{"reason": "locked or disabled"}})
		return Challenge{}, ErrLocked
	}
	if !s.hasher.CheckPasswordHash(password, a.hash) {
		failed := a.failed + 1
		var lock *time.Time
		if failed >= maxFailedLogins {
			t := now.Add(lockFor)
			lock, failed = &t, 0
		}
		_, _ = s.pool.Exec(ctx, `UPDATE platform_admins SET failed_logins = $2, locked_until = $3 WHERE id = $1`, a.ID, failed, lock)
		s.Audit(ctx, AuditEntry{AdminID: &a.ID, AdminEmail: a.Email, Action: "login", Outcome: "failed", IP: ip, Detail: map[string]any{"reason": "bad password", "locked": lock != nil}})
		return Challenge{}, ErrInvalidCredentials
	}
	_, _ = s.pool.Exec(ctx, `UPDATE platform_admins SET failed_logins = 0, locked_until = NULL WHERE id = $1`, a.ID)

	purpose := "mfa"
	if !a.MFAEnabled {
		purpose = "enroll"
	}
	tok, err := newToken()
	if err != nil {
		return Challenge{}, err
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO platform_admin_challenges (token_hash, admin_id, purpose, ip, user_agent, expires_at)
		VALUES ($1,$2,$3,$4,$5,$6)`, hashToken(tok), a.ID, purpose, ip, ua, now.Add(challengeTTL)); err != nil {
		return Challenge{}, err
	}
	return Challenge{Token: tok, Purpose: purpose}, nil
}

type challengeRow struct {
	admin   adminRow
	purpose string
	ip, ua  string
}

// takeChallenge loads a challenge and counts an attempt against it; too many
// attempts destroys it.
func (s *Service) takeChallenge(ctx context.Context, token, purpose string) (challengeRow, error) {
	var c challengeRow
	var adminID uuid.UUID
	var attempts int
	err := s.pool.QueryRow(ctx, `SELECT admin_id, purpose, attempts, ip, user_agent FROM platform_admin_challenges
		WHERE token_hash = $1 AND expires_at > now()`, hashToken(token)).Scan(&adminID, &c.purpose, &attempts, &c.ip, &c.ua)
	if err != nil || c.purpose != purpose {
		return c, ErrChallenge
	}
	if attempts+1 > challengeTries {
		_, _ = s.pool.Exec(ctx, `DELETE FROM platform_admin_challenges WHERE token_hash = $1`, hashToken(token))
		return c, ErrChallenge
	}
	_, _ = s.pool.Exec(ctx, `UPDATE platform_admin_challenges SET attempts = attempts + 1 WHERE token_hash = $1`, hashToken(token))
	if c.admin, err = s.adminByID(ctx, adminID); err != nil || c.admin.disabledAt != nil {
		return c, ErrChallenge
	}
	return c, nil
}

func (s *Service) requireCipher() error {
	if s.cipher == nil {
		return fmt.Errorf("%w: CREDENTIAL_ENCRYPTION_KEY is not set, so a second factor cannot be stored", ErrNotConfigured)
	}
	return nil
}

// EnrolStart makes a new authenticator secret for an admin who has none.
func (s *Service) EnrolStart(ctx context.Context, token string) (secret, url string, err error) {
	if err := s.requireCipher(); err != nil {
		return "", "", err
	}
	c, err := s.takeChallenge(ctx, token, "enroll")
	if err != nil {
		return "", "", err
	}
	secret, err = security.NewTOTPSecret()
	if err != nil {
		return "", "", err
	}
	enc, err := s.cipher.EncryptString(secret)
	if err != nil {
		return "", "", err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE platform_admins SET mfa_pending_enc = $2 WHERE id = $1`, c.admin.ID, enc); err != nil {
		return "", "", err
	}
	return secret, security.TOTPURL(issuer, c.admin.Email, secret), nil
}

// EnrolConfirm checks the first code, turns the second factor on, and starts the
// session. It returns the recovery codes, which are shown once.
func (s *Service) EnrolConfirm(ctx context.Context, token, code string) (Admin, string, time.Time, []string, error) {
	if err := s.requireCipher(); err != nil {
		return Admin{}, "", time.Time{}, nil, err
	}
	c, err := s.takeChallenge(ctx, token, "enroll")
	if err != nil {
		return Admin{}, "", time.Time{}, nil, err
	}
	if len(c.admin.pendingEnc) == 0 {
		return Admin{}, "", time.Time{}, nil, ErrChallenge
	}
	secret, err := s.cipher.DecryptString(c.admin.pendingEnc)
	if err != nil || !security.VerifyTOTP(secret, code, s.now()) {
		return Admin{}, "", time.Time{}, nil, ErrCode
	}
	codes, hashes, err := security.NewRecoveryCodes(10)
	if err != nil {
		return Admin{}, "", time.Time{}, nil, err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE platform_admins SET mfa_secret_enc = mfa_pending_enc, mfa_pending_enc = NULL,
		mfa_enabled_at = now(), recovery_hashes = $2 WHERE id = $1`, c.admin.ID, hashes); err != nil {
		return Admin{}, "", time.Time{}, nil, err
	}
	_, _ = s.pool.Exec(ctx, `DELETE FROM platform_admin_challenges WHERE token_hash = $1`, hashToken(token))
	c.admin.MFAEnabled = true
	tok, exp, err := s.newSession(ctx, c.admin.Admin, c.ip, c.ua)
	if err != nil {
		return Admin{}, "", time.Time{}, nil, err
	}
	s.Audit(ctx, AuditEntry{AdminID: &c.admin.ID, AdminEmail: c.admin.Email, Action: "mfa.enrolled", IP: c.ip})
	return c.admin.Admin, tok, exp, codes, nil
}

// VerifyMFA finishes a sign-in with a current authenticator code or a recovery code.
func (s *Service) VerifyMFA(ctx context.Context, token, code string) (Admin, string, time.Time, error) {
	if err := s.requireCipher(); err != nil {
		return Admin{}, "", time.Time{}, err
	}
	c, err := s.takeChallenge(ctx, token, "mfa")
	if err != nil {
		return Admin{}, "", time.Time{}, err
	}
	ok, err := s.checkSecondFactor(ctx, &c.admin, code)
	if err != nil {
		return Admin{}, "", time.Time{}, err
	}
	if !ok {
		s.Audit(ctx, AuditEntry{AdminID: &c.admin.ID, AdminEmail: c.admin.Email, Action: "login", Outcome: "failed", IP: c.ip, Detail: map[string]any{"reason": "bad second factor"}})
		return Admin{}, "", time.Time{}, ErrCode
	}
	_, _ = s.pool.Exec(ctx, `DELETE FROM platform_admin_challenges WHERE token_hash = $1`, hashToken(token))
	tok, exp, err := s.newSession(ctx, c.admin.Admin, c.ip, c.ua)
	if err != nil {
		return Admin{}, "", time.Time{}, err
	}
	_, _ = s.pool.Exec(ctx, `UPDATE platform_admins SET last_login_at = now() WHERE id = $1`, c.admin.ID)
	s.Audit(ctx, AuditEntry{AdminID: &c.admin.ID, AdminEmail: c.admin.Email, Action: "login", IP: c.ip})
	return c.admin.Admin, tok, exp, nil
}

// checkSecondFactor accepts a TOTP code, or a recovery code (which is then spent).
func (s *Service) checkSecondFactor(ctx context.Context, a *adminRow, code string) (bool, error) {
	if len(a.secretEnc) == 0 {
		return false, nil
	}
	secret, err := s.cipher.DecryptString(a.secretEnc)
	if err != nil {
		return false, err
	}
	if security.VerifyTOTP(secret, code, s.now()) {
		return true, nil
	}
	h := security.HashRecoveryCode(code)
	for i, rh := range a.recovery {
		if rh == h {
			rest := append(append([]string{}, a.recovery[:i]...), a.recovery[i+1:]...)
			_, _ = s.pool.Exec(ctx, `UPDATE platform_admins SET recovery_hashes = $2 WHERE id = $1`, a.ID, rest)
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) newSession(ctx context.Context, a Admin, ip, ua string) (string, time.Time, error) {
	tok, err := newToken()
	if err != nil {
		return "", time.Time{}, err
	}
	exp := s.now().Add(sessionTTL)
	_, err = s.pool.Exec(ctx, `INSERT INTO platform_admin_sessions (admin_id, token_hash, ip, user_agent, expires_at)
		VALUES ($1,$2,$3,$4,$5)`, a.ID, hashToken(tok), ip, ua, exp)
	return tok, exp, err
}

// Authenticate resolves a bearer token to an administrator. Sessions end after
// eight hours, or thirty minutes without use.
func (s *Service) Authenticate(ctx context.Context, token string) (Admin, uuid.UUID, error) {
	if token == "" {
		return Admin{}, uuid.Nil, ErrUnauthorized
	}
	var sid, aid uuid.UUID
	var seen time.Time
	err := s.pool.QueryRow(ctx, `SELECT id, admin_id, last_seen_at FROM platform_admin_sessions
		WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > now()`, hashToken(token)).Scan(&sid, &aid, &seen)
	if err != nil {
		return Admin{}, uuid.Nil, ErrUnauthorized
	}
	now := s.now()
	if now.Sub(seen) > sessionIdleTTL {
		_, _ = s.pool.Exec(ctx, `UPDATE platform_admin_sessions SET revoked_at = now() WHERE id = $1`, sid)
		return Admin{}, uuid.Nil, ErrUnauthorized
	}
	a, err := s.adminByID(ctx, aid)
	if err != nil || a.disabledAt != nil {
		return Admin{}, uuid.Nil, ErrUnauthorized
	}
	if now.Sub(seen) > time.Minute {
		_, _ = s.pool.Exec(ctx, `UPDATE platform_admin_sessions SET last_seen_at = now() WHERE id = $1`, sid)
	}
	return a.Admin, sid, nil
}

// Logout ends a session.
func (s *Service) Logout(ctx context.Context, sid uuid.UUID) {
	_, _ = s.pool.Exec(ctx, `UPDATE platform_admin_sessions SET revoked_at = now() WHERE id = $1`, sid)
}

// ChangePassword sets a new password, clears the must-change flag, and signs
// out every other session.
func (s *Service) ChangePassword(ctx context.Context, a Admin, sid uuid.UUID, current, next string) error {
	row, err := s.adminByID(ctx, a.ID)
	if err != nil || !s.hasher.CheckPasswordHash(current, row.hash) {
		return ErrInvalidCredentials
	}
	if len(next) < minPasswordLen || strings.EqualFold(next, a.Email) || next == current {
		return ErrWeakPassword
	}
	h, err := s.hasher.HashPassword(next)
	if err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE platform_admins SET password_hash = $2, must_change_password = FALSE WHERE id = $1`, a.ID, h); err != nil {
		return err
	}
	_, _ = s.pool.Exec(ctx, `UPDATE platform_admin_sessions SET revoked_at = now() WHERE admin_id = $1 AND id <> $2 AND revoked_at IS NULL`, a.ID, sid)
	s.Audit(ctx, AuditEntry{AdminID: &a.ID, AdminEmail: a.Email, Action: "password.changed"})
	return nil
}

// StepUp re-checks the second factor before a destructive action.
func (s *Service) StepUp(ctx context.Context, a Admin, code string) error {
	row, err := s.adminByID(ctx, a.ID)
	if err != nil || s.requireCipher() != nil {
		return ErrNotConfigured
	}
	ok, err := s.checkSecondFactor(ctx, &row, code)
	if err != nil || !ok {
		s.Audit(ctx, AuditEntry{AdminID: &a.ID, AdminEmail: a.Email, Action: "stepup", Outcome: "failed"})
		return ErrCode
	}
	return nil
}

// CreateAdmin makes an administrator with a one-time password they must change.
// Used by the seed command; there is deliberately no sign-up route.
func (s *Service) CreateAdmin(ctx context.Context, email, name, role string) (uuid.UUID, string, error) {
	if role != RoleViewer && role != RoleOperator {
		return uuid.Nil, "", fmt.Errorf("role must be %q or %q", RoleViewer, RoleOperator)
	}
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return uuid.Nil, "", err
	}
	pw := hex.EncodeToString(b)
	h, err := s.hasher.HashPassword(pw)
	if err != nil {
		return uuid.Nil, "", err
	}
	var id uuid.UUID
	err = s.pool.QueryRow(ctx, `INSERT INTO platform_admins (email, name, password_hash, role) VALUES ($1,$2,$3,$4) RETURNING id`,
		strings.TrimSpace(email), name, h, role).Scan(&id)
	if err != nil {
		return uuid.Nil, "", err
	}
	s.Audit(ctx, AuditEntry{AdminEmail: email, Action: "admin.created", TargetType: "admin", TargetID: id.String(), Detail: map[string]any{"role": role}})
	return id, pw, nil
}
