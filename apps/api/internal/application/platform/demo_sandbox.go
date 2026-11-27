package platform

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"company-brain/api/internal/security"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Sandbox demo links (migration 107). Each use of a sandbox link creates a
// brand-new workspace and owner for the visitor, seeds it with sample data and
// signs them in. The workspace is erased when they log out, when the link
// expires, or when it is revoked. A link with no expiry (the default, since
// links expire only when their uses are spent) makes the expiry branch inert:
// logout and revoke carry the erasure, and -ttl at mint time is the way to
// hand such links a lifetime again.
//
// Everything here acts on workspaces registered in demo_sandboxes, which this
// file alone writes, so neither seeding nor erasure can be aimed at a real
// workspace.

// ErrNotASandbox is returned when seeding or erasure is asked for a workspace
// that is not a live demo sandbox.
var ErrNotASandbox = errors.New("this workspace is not a live demo sandbox")

// SandboxSeeder fills a freshly created sandbox. It is given the workspace id
// and the owner's access token; it must write only through that token.
type SandboxSeeder func(ctx context.Context, orgID uuid.UUID, accessToken string) error

// SandboxPurger erases a whole workspace (rows, files, graph, cached keys).
type SandboxPurger func(ctx context.Context, orgID uuid.UUID) error

type sandboxDeps struct {
	seed  SandboxSeeder
	purge SandboxPurger
}

// SetSandboxDeps wires what sandbox links need beyond Postgres. Without both,
// sandbox links refuse to open rather than leave an unseeded or unerasable
// workspace behind.
func (s *DemoAccessService) SetSandboxDeps(seed SandboxSeeder, purge SandboxPurger) {
	s.sb = sandboxDeps{seed: seed, purge: purge}
}

// MintSandbox creates a sandbox link and returns the plaintext token, which
// exists only in the return value.
func (s *DemoAccessService) MintSandbox(ctx context.Context, label string, maxUses int, ttl time.Duration) (string, *DemoLink, error) {
	if maxUses <= 0 {
		maxUses = DemoDefaultMaxUses
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, err
	}
	token := demoTokenPrefix + base64.RawURLEncoding.EncodeToString(buf)
	l := &DemoLink{Label: label, Mode: DemoModeSandbox, MaxUses: maxUses}
	if ttl > 0 {
		l.ExpiresAt = time.Now().Add(ttl)
	}
	if err := s.pg.Pool.QueryRow(ctx, `
		INSERT INTO demo_access_links (token_hash, label, mode, max_uses, expires_at)
		VALUES ($1, $2, 'sandbox', $3, COALESCE($4::timestamptz, 'infinity'::timestamptz)) RETURNING id`,
		hashDemoToken(token), label, maxUses, nullableTime(l.ExpiresAt)).Scan(&l.ID); err != nil {
		return "", nil, err
	}
	return token, l, nil
}

// redeemSandbox consumes one use of a sandbox link (the same single guarded
// UPDATE as viewer links) and builds the visitor's workspace. handled is false
// when hash is not a usable sandbox link, so the caller can explain why.
func (s *DemoAccessService) redeemSandbox(ctx context.Context, hash, ip, userAgent string) (res *LoginResult, handled bool, err error) {
	var linkID uuid.UUID
	var label string
	err = s.pg.Pool.QueryRow(ctx, `
		UPDATE demo_access_links SET used_count = used_count + 1
		WHERE token_hash = $1 AND mode = 'sandbox'
		  AND revoked_at IS NULL AND expires_at > now() AND used_count < max_uses
		RETURNING id, label`, hash).Scan(&linkID, &label)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	refund := func() {
		_, _ = s.pg.Pool.Exec(ctx, `UPDATE demo_access_links SET used_count = used_count - 1 WHERE id = $1 AND used_count > 0`, linkID)
	}
	if s.sb.seed == nil || s.sb.purge == nil || s.auth == nil {
		refund()
		return nil, true, errors.New("sandbox demos aren't available on this server")
	}

	orgID, userID, err := s.createSandbox(ctx, linkID, label)
	if err != nil {
		refund()
		return nil, true, err
	}
	s.auth.grantStarterCoins(ctx, orgID, userID)
	res, err = s.auth.issueSession(ctx, userID, orgID, RoleOwner, userAgent, "", "", ip, "")
	if err != nil {
		refund()
		_ = s.wipeSandbox(ctx, orgID, "session could not be issued")
		return nil, true, err
	}
	res.DemoSandbox = true

	var sid uuid.UUID
	var sessionID *uuid.UUID
	if s.pg.Pool.QueryRow(ctx, `SELECT id FROM sessions WHERE refresh_token = $1`, res.RefreshToken).Scan(&sid) == nil {
		sessionID = &sid
	}
	_, _ = s.pg.Pool.Exec(ctx, `INSERT INTO demo_access_uses (link_id, outcome, session_id, ip, user_agent) VALUES ($1, 'granted', $2, $3, $4)`,
		linkID, sessionID, ip, truncate(userAgent, 300))

	// Seed in the background: the visitor lands on a dashboard that fills in as
	// the notes are ingested.
	go func(token string) { // #nosec G118 -- detached background work intentionally outlives the request
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		_ = s.SeedSandbox(sctx, orgID, token)
	}(res.AccessToken)
	return res, true, nil
}

// SeedSandbox runs the seeder against orgID, but only if orgID is a live demo
// sandbox. It is the single door to seeding.
func (s *DemoAccessService) SeedSandbox(ctx context.Context, orgID uuid.UUID, accessToken string) error {
	var live bool
	if err := s.pg.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM demo_sandboxes WHERE org_id = $1 AND wiped_at IS NULL)`, orgID).Scan(&live); err != nil {
		return err
	}
	if !live {
		return ErrNotASandbox
	}
	if s.sb.seed == nil {
		return errors.New("no seeder configured")
	}
	return s.sb.seed(ctx, orgID, accessToken)
}

// createSandbox makes the visitor's workspace, owner and registry row in one
// transaction.
func (s *DemoAccessService) createSandbox(ctx context.Context, linkID uuid.UUID, label string) (orgID, userID uuid.UUID, err error) {
	secret := make([]byte, 32)
	if _, err = rand.Read(secret); err != nil {
		return
	}
	hash, err := security.NewPasswordHasher().HashPassword(hex.EncodeToString(secret))
	if err != nil {
		return
	}
	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx)

	name := "Harbourline Freight (demo)"
	if err = tx.QueryRow(ctx, `INSERT INTO organizations (name, plan) VALUES ($1, 'team') RETURNING id`, name).Scan(&orgID); err != nil {
		return orgID, userID, fmt.Errorf("couldn't create the demo workspace: %w", err)
	}
	email := fmt.Sprintf("sandbox-%s@demo.invalid", uuid.NewString()[:12])
	if err = tx.QueryRow(ctx, `
		INSERT INTO users (email, name, password_hash, status, email_verified_at)
		VALUES ($1, $2, $3, 'active', now()) RETURNING id`, email, "Demo visitor", hash).Scan(&userID); err != nil {
		return orgID, userID, fmt.Errorf("couldn't create the demo user: %w", err)
	}
	if _, err = tx.Exec(ctx, `UPDATE organizations SET created_by = $1 WHERE id = $2`, userID, orgID); err != nil {
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, 'owner')`, orgID, userID); err != nil {
		return
	}
	if _, err = tx.Exec(ctx, `UPDATE users SET active_org_id = $1 WHERE id = $2`, orgID, userID); err != nil {
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO demo_sandboxes (link_id, org_id, user_id) VALUES ($1, $2, $3)`, linkID, orgID, userID); err != nil {
		return
	}
	err = tx.Commit(ctx)
	return
}

// wipeSandbox erases one registered sandbox: the workspace through the full
// purge, then the visitor's account. Safe to call twice; only a live sandbox
// is touched.
func (s *DemoAccessService) wipeSandbox(ctx context.Context, orgID uuid.UUID, reason string) error {
	if s.sb.purge == nil {
		return errors.New("no purger configured")
	}
	var userID uuid.UUID
	err := s.pg.Pool.QueryRow(ctx, `
		UPDATE demo_sandboxes SET wiped_at = now(), wipe_reason = $2
		WHERE org_id = $1 AND wiped_at IS NULL RETURNING user_id`, orgID, reason).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // already wiped, or never a sandbox: nothing to do
	}
	if err != nil {
		return err
	}
	if err := s.sb.purge(ctx, orgID); err != nil {
		// Leave it claimable so the sweep tries again.
		_, _ = s.pg.Pool.Exec(ctx, `UPDATE demo_sandboxes SET wiped_at = NULL, wipe_reason = NULL WHERE org_id = $1`, orgID)
		return err
	}
	// The account only ever existed for this sandbox (it is registered as its
	// only user), so it goes with it; its sessions cascade.
	_, err = s.pg.Pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	return err
}

// WipeUserSandbox erases the sandbox this user owns, if they are a demo
// visitor. It is what logout calls; for anyone else it does nothing.
func (s *DemoAccessService) WipeUserSandbox(ctx context.Context, userID uuid.UUID) error {
	var orgID uuid.UUID
	err := s.pg.Pool.QueryRow(ctx, `SELECT org_id FROM demo_sandboxes WHERE user_id = $1 AND wiped_at IS NULL`, userID).Scan(&orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.wipeSandbox(ctx, orgID, "visitor logged out")
}

// SweepSandboxes erases sandboxes whose link has expired or been revoked, and
// returns how many it erased.
func (s *DemoAccessService) SweepSandboxes(ctx context.Context) (int, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT sb.org_id FROM demo_sandboxes sb JOIN demo_access_links l ON l.id = sb.link_id
		WHERE sb.wiped_at IS NULL AND (l.expires_at <= now() OR l.revoked_at IS NOT NULL)`)
	if err != nil {
		return 0, err
	}
	var orgs []uuid.UUID
	for rows.Next() {
		var o uuid.UUID
		if err := rows.Scan(&o); err != nil {
			rows.Close()
			return 0, err
		}
		orgs = append(orgs, o)
	}
	rows.Close()
	// One sandbox that will not erase must not hold the rest back; it stays
	// registered and is tried again on the next sweep.
	n := 0
	var firstErr error
	for _, o := range orgs {
		if err := s.wipeSandbox(ctx, o, "link expired or revoked"); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		n++
	}
	return n, firstErr
}

// RunSandboxSweeper sweeps on an interval until ctx ends.
func (s *DemoAccessService) RunSandboxSweeper(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			_, _ = s.SweepSandboxes(ctx)
		}
	}
}

func (s *DemoAccessService) wipeLinkSandboxes(ctx context.Context, labelOrID, reason string) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT sb.org_id FROM demo_sandboxes sb JOIN demo_access_links l ON l.id = sb.link_id
		WHERE sb.wiped_at IS NULL AND (l.label = $1 OR l.id::text = $1)`, labelOrID)
	if err != nil {
		return
	}
	var orgs []uuid.UUID
	for rows.Next() {
		var o uuid.UUID
		if rows.Scan(&o) == nil {
			orgs = append(orgs, o)
		}
	}
	rows.Close()
	for _, o := range orgs {
		_ = s.wipeSandbox(ctx, o, reason)
	}
}
