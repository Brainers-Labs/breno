package platform

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/security"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Demo access links (migration 106) sign a visitor in as one existing viewer
// of one workspace, a fixed number of times. The role is re-read from the
// membership on every redemption, inside the statement that consumes the use,
// so a link can never sign anyone in above viewer, even if the member was
// promoted after the link was minted.

const (
	demoTokenPrefix = "bdm_"
	// Link modes: viewer signs in to an existing workspace read-only; sandbox
	// makes a fresh seeded workspace per use (demo_sandbox.go).
	DemoModeViewer  = "viewer"
	DemoModeSandbox = "sandbox"
	// DemoDefaultMaxUses is how many times a link works unless the operator
	// asks otherwise.
	DemoDefaultMaxUses = 3
	// DemoLinkNeverExpires means links have no time expiry by default: a
	// link stops working when its uses are spent or it is revoked, not when
	// a clock runs out. The stored expires_at is timestamptz 'infinity'
	// (DemoLink.ExpiresAt is the zero time); the database column stays NOT
	// NULL and every comparison (`expires_at > now()`, `<= now()`) already
	// treats infinity as intended.
	DemoLinkNeverExpires = time.Duration(0)
)

var (
	ErrDemoLinkInvalid   = errors.New("this demo link isn't valid")
	ErrDemoLinkExpired   = errors.New("this demo link has expired")
	ErrDemoLinkRevoked   = errors.New("this demo link has been revoked")
	ErrDemoLinkExhausted = errors.New("this demo link has already been used the maximum number of times")
	ErrDemoNotViewer     = errors.New("demo links only sign in read-only (viewer) members")
)

// DemoLink is a link as the operator sees it. The token itself is never
// stored, so it is not here.
type DemoLink struct {
	ID        uuid.UUID  `json:"id"`
	Label     string     `json:"label"`
	Mode      string     `json:"mode"`
	OrgID     *uuid.UUID `json:"org_id,omitempty"`
	UserID    *uuid.UUID `json:"user_id,omitempty"`
	MaxUses   int        `json:"max_uses"`
	UsedCount int        `json:"used_count"`
	ExpiresAt time.Time  `json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
}

// DemoAccessService mints, redeems and revokes demo access links. auth is only
// needed to redeem; the operator commands pass nil.
type DemoAccessService struct {
	pg   *postgres.Client
	auth *AuthService
	sb   sandboxDeps
}

func NewDemoAccessService(pg *postgres.Client, auth *AuthService) *DemoAccessService {
	return &DemoAccessService{pg: pg, auth: auth}
}

func hashDemoToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// EnsureViewer returns the user with this email as a viewer of the workspace,
// creating the user (with no usable password: they can only arrive through a
// link) and the viewer membership if they don't exist. An existing member of
// any other role is refused rather than demoted.
func (s *DemoAccessService) EnsureViewer(ctx context.Context, orgID uuid.UUID, email, name string) (uuid.UUID, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return uuid.Nil, errors.New("an email is required")
	}
	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx)

	var userID uuid.UUID
	err = tx.QueryRow(ctx, `SELECT id FROM users WHERE lower(email) = $1 AND deleted_at IS NULL`, email).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		// A bcrypt hash of 32 random bytes nobody sees: password sign-in is closed.
		secret := make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			return uuid.Nil, err
		}
		hash, err := security.NewPasswordHasher().HashPassword(hex.EncodeToString(secret))
		if err != nil {
			return uuid.Nil, err
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO users (email, name, password_hash, status, email_verified_at)
			VALUES ($1, $2, $3, 'active', now()) RETURNING id`, email, name, hash).Scan(&userID); err != nil {
			return uuid.Nil, fmt.Errorf("couldn't create the demo user: %w", err)
		}
	} else if err != nil {
		return uuid.Nil, err
	}

	var role string
	err = tx.QueryRow(ctx, `SELECT role FROM organization_members WHERE org_id = $1 AND user_id = $2 AND deleted_at IS NULL`, orgID, userID).Scan(&role)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if _, err := tx.Exec(ctx, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, 'viewer')`, orgID, userID); err != nil {
			return uuid.Nil, fmt.Errorf("couldn't add the viewer: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET active_org_id = $1 WHERE id = $2 AND active_org_id IS NULL`, orgID, userID); err != nil {
			return uuid.Nil, err
		}
	case err != nil:
		return uuid.Nil, err
	case role != RoleViewer:
		return uuid.Nil, ErrDemoNotViewer
	}
	return userID, tx.Commit(ctx)
}

// Mint creates a link for an existing viewer and returns the plaintext token,
// which exists only in the return value. ttl of zero (DemoLinkNeverExpires)
// stores expires_at as 'infinity': the link never expires by time; it stops
// when its uses are spent or it is revoked.
func (s *DemoAccessService) Mint(ctx context.Context, orgID, userID uuid.UUID, label string, maxUses int, ttl time.Duration) (string, *DemoLink, error) {
	if maxUses <= 0 {
		maxUses = DemoDefaultMaxUses
	}
	var role string
	err := s.pg.Pool.QueryRow(ctx, `SELECT role FROM organization_members WHERE org_id = $1 AND user_id = $2 AND deleted_at IS NULL`, orgID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, ErrNotAMember
	}
	if err != nil {
		return "", nil, err
	}
	if role != RoleViewer {
		return "", nil, ErrDemoNotViewer
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, err
	}
	token := demoTokenPrefix + base64.RawURLEncoding.EncodeToString(buf)
	l := &DemoLink{Label: label, Mode: DemoModeViewer, OrgID: &orgID, UserID: &userID, MaxUses: maxUses}
	if ttl > 0 {
		l.ExpiresAt = time.Now().Add(ttl)
	}
	if err := s.pg.Pool.QueryRow(ctx, `
		INSERT INTO demo_access_links (token_hash, label, org_id, user_id, max_uses, expires_at)
		VALUES ($1, $2, $3, $4, $5, COALESCE($6::timestamptz, 'infinity'::timestamptz)) RETURNING id`,
		hashDemoToken(token), label, orgID, userID, maxUses, nullableTime(l.ExpiresAt)).Scan(&l.ID); err != nil {
		return "", nil, err
	}
	return token, l, nil
}

// nullableTime maps the never-expires sentinel (zero time) to SQL NULL, which
// the INSERT COALESCEs into 'infinity'.
func nullableTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// Redeem exchanges a token for a viewer session. The use is consumed by one
// UPDATE whose WHERE clause carries every rule (not revoked, not expired,
// uses left, member still a viewer), so concurrent redemptions cannot exceed
// max_uses. Refusals are written to the audit table too.
func (s *DemoAccessService) Redeem(ctx context.Context, token, ip, userAgent string) (*LoginResult, error) {
	if !strings.HasPrefix(token, demoTokenPrefix) || len(token) > 200 {
		return nil, ErrDemoLinkInvalid
	}
	hash := hashDemoToken(token)

	var linkID, orgID, userID uuid.UUID
	var role string
	err := s.pg.Pool.QueryRow(ctx, `
		UPDATE demo_access_links l SET used_count = l.used_count + 1
		FROM organization_members om, users u
		WHERE l.token_hash = $1 AND l.mode = 'viewer'
		  AND l.revoked_at IS NULL AND l.expires_at > now() AND l.used_count < l.max_uses
		  AND om.org_id = l.org_id AND om.user_id = l.user_id AND om.deleted_at IS NULL AND om.role = 'viewer'
		  AND u.id = l.user_id AND u.deleted_at IS NULL AND u.status = 'active'
		RETURNING l.id, l.org_id, l.user_id, om.role`, hash).Scan(&linkID, &orgID, &userID, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		// Not a usable viewer link: it may be a sandbox link, which makes its
		// own workspace instead of joining one.
		if res, handled, err := s.redeemSandbox(ctx, hash, ip, userAgent); handled {
			return res, err
		}
		return nil, s.refusal(ctx, hash, ip, userAgent)
	}
	if err != nil {
		return nil, err
	}

	res, err := s.auth.issueSession(ctx, userID, orgID, role, userAgent, "", "", ip, "")
	if err != nil {
		// No session was handed out, so the visitor keeps the use.
		_, _ = s.pg.Pool.Exec(ctx, `UPDATE demo_access_links SET used_count = used_count - 1 WHERE id = $1 AND used_count > 0`, linkID)
		return nil, err
	}
	var sessionID *uuid.UUID
	var sid uuid.UUID
	if s.pg.Pool.QueryRow(ctx, `SELECT id FROM sessions WHERE refresh_token = $1`, res.RefreshToken).Scan(&sid) == nil {
		sessionID = &sid
	}
	_, _ = s.pg.Pool.Exec(ctx, `INSERT INTO demo_access_uses (link_id, outcome, session_id, ip, user_agent) VALUES ($1, 'granted', $2, $3, $4)`,
		linkID, sessionID, ip, truncate(userAgent, 300))
	return res, nil
}

// refusal works out why the guarded UPDATE matched nothing, records it, and
// returns the matching error.
func (s *DemoAccessService) refusal(ctx context.Context, hash, ip, userAgent string) error {
	var id uuid.UUID
	var used, max int
	var expired, revoked, viewer bool
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT l.id, l.used_count, l.max_uses, l.expires_at <= now(), l.revoked_at IS NOT NULL,
		       (l.mode = 'sandbox' OR EXISTS (SELECT 1 FROM organization_members om WHERE om.org_id = l.org_id AND om.user_id = l.user_id
		               AND om.deleted_at IS NULL AND om.role = 'viewer'))
		FROM demo_access_links l WHERE l.token_hash = $1`, hash).Scan(&id, &used, &max, &expired, &revoked, &viewer)
	if err != nil {
		return ErrDemoLinkInvalid
	}
	outcome, out := "not_viewer", ErrDemoNotViewer
	switch {
	case revoked:
		outcome, out = "revoked", ErrDemoLinkRevoked
	case expired:
		outcome, out = "expired", ErrDemoLinkExpired
	case used >= max:
		outcome, out = "exhausted", ErrDemoLinkExhausted
	case viewer:
		// Every rule holds yet the update matched nothing: the account is
		// disabled or gone. Don't say more than "invalid".
		outcome, out = "invalid", ErrDemoLinkInvalid
	}
	_, _ = s.pg.Pool.Exec(ctx, `INSERT INTO demo_access_uses (link_id, outcome, ip, user_agent) VALUES ($1, $2, $3, $4)`,
		id, outcome, ip, truncate(userAgent, 300))
	return out
}

// Revoke stops a link working and signs out the sessions it opened. It
// matches by label or id and returns how many links it revoked.
func (s *DemoAccessService) Revoke(ctx context.Context, labelOrID string) (int, error) {
	tag, err := s.pg.Pool.Exec(ctx, `
		UPDATE demo_access_links SET revoked_at = now()
		WHERE revoked_at IS NULL AND (label = $1 OR id::text = $1)`, labelOrID)
	if err != nil {
		return 0, err
	}
	s.wipeLinkSandboxes(ctx, labelOrID, "link revoked")
	// Sessions of links revoked earlier are swept too, so a second call
	// finishes a half-done revoke.
	if _, err := s.pg.Pool.Exec(ctx, `
		UPDATE sessions SET revoked_at = now()
		WHERE revoked_at IS NULL AND id IN (
			SELECT u.session_id FROM demo_access_uses u JOIN demo_access_links l ON l.id = u.link_id
			WHERE u.session_id IS NOT NULL AND (l.label = $1 OR l.id::text = $1))`, labelOrID); err != nil {
		return int(tag.RowsAffected()), err
	}
	return int(tag.RowsAffected()), nil
}

// List returns every link, newest first. A never-expiring link's
// 'infinity' expires_at comes back as the zero time (pgx holds
// time.Time it cannot scan infinity into), which callers render as "never".
func (s *DemoAccessService) List(ctx context.Context) ([]DemoLink, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT id, label, mode, org_id, user_id, max_uses, used_count,
		       (CASE WHEN expires_at = 'infinity'::timestamptz THEN NULL ELSE expires_at END),
		       revoked_at
		FROM demo_access_links ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DemoLink
	for rows.Next() {
		var l DemoLink
		var expires *time.Time
		if err := rows.Scan(&l.ID, &l.Label, &l.Mode, &l.OrgID, &l.UserID, &l.MaxUses, &l.UsedCount, &expires, &l.RevokedAt); err != nil {
			return nil, err
		}
		if expires != nil {
			l.ExpiresAt = *expires
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
