package integration

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/security"
	"company-brain/api/internal/workspacesecurity"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type sandboxFixture struct {
	*demoFixture
	auth *platform.AuthService

	mu     sync.Mutex
	seeded []uuid.UUID
	done   chan struct{}
}

// newSandboxFixture wires sandbox links the way bootstrap does: a recording
// seeder, the real workspace purge, and the logout hook.
func newSandboxFixture(t *testing.T) *sandboxFixture {
	t.Helper()
	pool := testPool(t)
	client := &postgres.Client{Pool: pool}
	jwt, err := security.NewJWTProvider(demoJWTSecret)
	if err != nil {
		t.Fatal(err)
	}
	auth := platform.NewAuthService(client, jwt, security.NewPasswordHasher())
	svc := platform.NewDemoAccessService(client, auth)
	sec := workspacesecurity.NewService(pool, nil, slog.Default())
	f := &sandboxFixture{
		demoFixture: &demoFixture{pool: pool, svc: svc, jwt: jwt, org: seedOrg(t, pool, "Real Org")},
		auth:        auth,
		done:        make(chan struct{}, 16),
	}
	svc.SetSandboxDeps(func(_ context.Context, org uuid.UUID, _ string) error {
		f.mu.Lock()
		f.seeded = append(f.seeded, org)
		f.mu.Unlock()
		f.done <- struct{}{}
		return nil
	}, sec.PurgeNow)
	auth.SetLogoutHook(func(ctx context.Context, userID uuid.UUID) { _ = svc.WipeUserSandbox(ctx, userID) })
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE email LIKE '%@demo-access.test'`)
	})
	return f
}

func (f *sandboxFixture) waitSeeded(t *testing.T, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		select {
		case <-f.done:
		case <-time.After(5 * time.Second):
			t.Fatalf("seeder was called %d times, want %d", i, n)
		}
	}
}

func (f *sandboxFixture) mintSandbox(t *testing.T, label string, ttl time.Duration) (string, *platform.DemoLink) {
	t.Helper()
	token, link, err := f.svc.MintSandbox(context.Background(), label, 2, ttl)
	if err != nil {
		t.Fatal(err)
	}
	return token, link
}

func (f *sandboxFixture) cleanup(t *testing.T, rs ...*platform.LoginResult) {
	t.Helper()
	t.Cleanup(func() {
		for _, r := range rs {
			_, _ = f.pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, r.OrgID)
			_, _ = f.pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, r.UserID)
		}
	})
}

func countRows(t *testing.T, pool *pgxpool.Pool, sql string, arg uuid.UUID) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, arg).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func orgExists(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) bool {
	return countRows(t, pool, `SELECT count(*) FROM organizations WHERE id = $1`, id) > 0
}

func userExists(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) bool {
	return countRows(t, pool, `SELECT count(*) FROM users WHERE id = $1`, id) > 0
}

// Every use makes its own workspace, seeds only that one, signs the visitor in
// as its owner, and the third use is refused.
func TestSandbox_EachUseGetsItsOwnSeededWorkspace(t *testing.T) {
	f := newSandboxFixture(t)
	ctx := context.Background()
	token, _ := f.mintSandbox(t, "sbx", time.Hour)

	a, err := f.svc.Redeem(ctx, token, "192.0.2.1", "ua")
	if err != nil {
		t.Fatal(err)
	}
	b, err := f.svc.Redeem(ctx, token, "192.0.2.1", "ua")
	if err != nil {
		t.Fatal(err)
	}
	f.cleanup(t, a, b)
	if a.OrgID == b.OrgID || a.UserID == b.UserID || a.OrgID == f.org {
		t.Fatalf("workspaces are not distinct: %v %v %v", a.OrgID, b.OrgID, f.org)
	}
	if a.Role != platform.RoleOwner || !a.DemoSandbox || !b.DemoSandbox {
		t.Fatalf("role=%q demo_sandbox=%v/%v", a.Role, a.DemoSandbox, b.DemoSandbox)
	}
	f.waitSeeded(t, 2)
	f.mu.Lock()
	seeded := append([]uuid.UUID(nil), f.seeded...)
	f.mu.Unlock()
	for _, o := range seeded {
		if o != a.OrgID && o != b.OrgID {
			t.Fatalf("seeder was pointed at %v, which is neither sandbox", o)
		}
	}
	if _, err := f.svc.Redeem(ctx, token, "", ""); !errors.Is(err, platform.ErrDemoLinkExhausted) {
		t.Fatalf("third use: %v", err)
	}
	var live int
	_ = f.pool.QueryRow(ctx, `SELECT count(*) FROM demo_sandboxes WHERE wiped_at IS NULL AND org_id = ANY($1)`, []uuid.UUID{a.OrgID, b.OrgID}).Scan(&live)
	if live != 2 {
		t.Fatalf("registered sandboxes = %d, want 2 (a refused use must not create one)", live)
	}
}

// The only door to seeding refuses any workspace that is not a live sandbox.
func TestSandbox_SeedRefusesAWorkspaceThatIsNotASandbox(t *testing.T) {
	f := newSandboxFixture(t)
	if err := f.svc.SeedSandbox(context.Background(), f.org, "tok"); !errors.Is(err, platform.ErrNotASandbox) {
		t.Fatalf("got %v, want ErrNotASandbox", err)
	}
	if err := f.svc.SeedSandbox(context.Background(), uuid.New(), "tok"); !errors.Is(err, platform.ErrNotASandbox) {
		t.Fatalf("unknown org: got %v", err)
	}
	select {
	case <-f.done:
		t.Fatal("the seeder ran for a non-sandbox workspace")
	default:
	}
}

// Logging out erases that visitor's workspace and account and nobody else's.
func TestSandbox_LogoutErasesOnlyThatVisitorsSandbox(t *testing.T) {
	f := newSandboxFixture(t)
	ctx := context.Background()
	token, _ := f.mintSandbox(t, "logout", time.Hour)
	a, err := f.svc.Redeem(ctx, token, "", "ua")
	if err != nil {
		t.Fatal(err)
	}
	b, err := f.svc.Redeem(ctx, token, "", "ua")
	if err != nil {
		t.Fatal(err)
	}
	f.cleanup(t, a, b)
	f.waitSeeded(t, 2)

	var sessionA uuid.UUID
	if err := f.pool.QueryRow(ctx, `SELECT id FROM sessions WHERE user_id = $1`, a.UserID).Scan(&sessionA); err != nil {
		t.Fatal(err)
	}
	if err := f.auth.Logout(ctx, sessionA); err != nil {
		t.Fatal(err)
	}
	if orgExists(t, f.pool, a.OrgID) || userExists(t, f.pool, a.UserID) {
		t.Fatal("logging out left the visitor's workspace or account behind")
	}
	if !orgExists(t, f.pool, b.OrgID) || !userExists(t, f.pool, b.UserID) {
		t.Fatal("logging out erased another visitor's sandbox")
	}
	if !orgExists(t, f.pool, f.org) {
		t.Fatal("logging out erased a real workspace")
	}
	var reason *string
	if err := f.pool.QueryRow(ctx, `SELECT wipe_reason FROM demo_sandboxes WHERE org_id = $1`, a.OrgID).Scan(&reason); err != nil || reason == nil {
		t.Fatalf("the registry should record the wipe: %v %v", reason, err)
	}
}

// A normal member or viewer logging out never triggers an erasure.
func TestSandbox_OrdinaryLogoutErasesNothing(t *testing.T) {
	f := newSandboxFixture(t)
	ctx := context.Background()
	_, _, userID := f.mint(t, "viewer", 2, time.Hour) // a viewer of the real org
	var sid uuid.UUID
	if err := f.pool.QueryRow(ctx, `
		INSERT INTO sessions (user_id, refresh_token, expires_at) VALUES ($1, $2, now() + interval '1 day') RETURNING id`,
		userID, uuid.NewString()).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	if err := f.auth.Logout(ctx, sid); err != nil {
		t.Fatal(err)
	}
	if !orgExists(t, f.pool, f.org) || !userExists(t, f.pool, userID) {
		t.Fatal("an ordinary logout erased a real workspace or account")
	}
}

// Expired and revoked links take their sandboxes with them; live ones stay.
func TestSandbox_SweepAndRevokeErase(t *testing.T) {
	f := newSandboxFixture(t)
	ctx := context.Background()
	oldTok, oldLink := f.mintSandbox(t, "old", time.Hour)
	liveTok, _ := f.mintSandbox(t, "live", time.Hour)
	revTok, _ := f.mintSandbox(t, "rev", time.Hour)
	old, err := f.svc.Redeem(ctx, oldTok, "", "")
	if err != nil {
		t.Fatal(err)
	}
	live, err := f.svc.Redeem(ctx, liveTok, "", "")
	if err != nil {
		t.Fatal(err)
	}
	rev, err := f.svc.Redeem(ctx, revTok, "", "")
	if err != nil {
		t.Fatal(err)
	}
	f.cleanup(t, old, live, rev)
	f.waitSeeded(t, 3)

	if _, err := f.pool.Exec(ctx, `UPDATE demo_access_links SET expires_at = now() - interval '1 minute' WHERE id = $1`, oldLink.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SweepSandboxes(ctx); err != nil {
		t.Fatal(err)
	}
	if orgExists(t, f.pool, old.OrgID) || userExists(t, f.pool, old.UserID) {
		t.Fatal("an expired link's sandbox survived the sweep")
	}
	if !orgExists(t, f.pool, live.OrgID) {
		t.Fatal("the sweep erased a sandbox whose link is still valid")
	}
	if n, err := f.svc.Revoke(ctx, "rev"); err != nil || n != 1 {
		t.Fatalf("Revoke = %d, %v", n, err)
	}
	if orgExists(t, f.pool, rev.OrgID) || userExists(t, f.pool, rev.UserID) {
		t.Fatal("revoking a link left its sandbox behind")
	}
	if !orgExists(t, f.pool, live.OrgID) || !orgExists(t, f.pool, f.org) {
		t.Fatal("revoke or sweep erased something it should not have")
	}
}

// Without a seeder and purger a sandbox link refuses honestly and keeps its use.
func TestSandbox_UnconfiguredServerRefusesAndKeepsTheUse(t *testing.T) {
	f := newDemoFixture(t)
	token, link, err := f.svc.MintSandbox(context.Background(), "unconf", 2, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Redeem(context.Background(), token, "", ""); err == nil {
		t.Fatal("a sandbox link opened on a server that cannot seed or erase")
	}
	if n := f.usedCount(t, link.ID); n != 0 {
		t.Fatalf("used_count = %d, want 0", n)
	}
}
