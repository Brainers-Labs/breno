package integration

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/infrastructure/database/postgres"
	dochttp "company-brain/api/internal/interfaces/http"
	"company-brain/api/internal/middleware"
	"company-brain/api/internal/security"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const demoJWTSecret = "integration-test-secret-that-is-long-enough"

type demoFixture struct {
	pool *pgxpool.Pool
	svc  *platform.DemoAccessService
	jwt  *security.JWTProvider
	org  uuid.UUID
}

func newDemoFixture(t *testing.T) *demoFixture {
	t.Helper()
	pool := testPool(t)
	client := &postgres.Client{Pool: pool}
	jwt, err := security.NewJWTProvider(demoJWTSecret)
	if err != nil {
		t.Fatal(err)
	}
	auth := platform.NewAuthService(client, jwt, security.NewPasswordHasher())
	f := &demoFixture{pool: pool, svc: platform.NewDemoAccessService(client, auth), jwt: jwt, org: seedOrg(t, pool, "Demo Org")}
	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `DELETE FROM users WHERE email LIKE '%@demo-access.test'`)
	})
	return f
}

// mint makes a fresh viewer and a link for it.
func (f *demoFixture) mint(t *testing.T, label string, maxUses int, ttl time.Duration) (token string, link *platform.DemoLink, userID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	email := label + "-" + uuid.NewString()[:8] + "@demo-access.test"
	userID, err := f.svc.EnsureViewer(ctx, f.org, email, label)
	if err != nil {
		t.Fatalf("EnsureViewer: %v", err)
	}
	token, link, err = f.svc.Mint(ctx, f.org, userID, label, maxUses, ttl)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	return token, link, userID
}

func (f *demoFixture) outcomes(t *testing.T, linkID uuid.UUID) map[string]int {
	t.Helper()
	rows, err := f.pool.Query(context.Background(), `SELECT outcome, count(*) FROM demo_access_uses WHERE link_id = $1 GROUP BY outcome`, linkID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var o string
		var n int
		if err := rows.Scan(&o, &n); err != nil {
			t.Fatal(err)
		}
		out[o] = n
	}
	return out
}

func (f *demoFixture) usedCount(t *testing.T, linkID uuid.UUID) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), `SELECT used_count FROM demo_access_links WHERE id = $1`, linkID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A two-use link signs in twice, as a viewer, and refuses the third time with
// the reason; the three attempts are all in the audit trail.
func TestDemoAccess_WorksTwiceThenRefuses(t *testing.T) {
	f := newDemoFixture(t)
	ctx := context.Background()
	token, link, userID := f.mint(t, "twice", 2, time.Hour)

	for i := 1; i <= 2; i++ {
		res, err := f.svc.Redeem(ctx, token, "203.0.113.7", "TestAgent/1")
		if err != nil {
			t.Fatalf("use %d: %v", i, err)
		}
		if res.Role != platform.RoleViewer || res.OrgID != f.org || res.UserID != userID || res.AccessToken == "" {
			t.Fatalf("use %d: unexpected session %+v", i, res)
		}
	}
	if _, err := f.svc.Redeem(ctx, token, "203.0.113.7", "TestAgent/1"); !errors.Is(err, platform.ErrDemoLinkExhausted) {
		t.Fatalf("third use: got %v, want ErrDemoLinkExhausted", err)
	}
	if n := f.usedCount(t, link.ID); n != 2 {
		t.Fatalf("used_count = %d, want 2", n)
	}
	got := f.outcomes(t, link.ID)
	if got["granted"] != 2 || got["exhausted"] != 1 {
		t.Fatalf("audit outcomes = %v, want 2 granted + 1 exhausted", got)
	}
	var ip, ua string
	if err := f.pool.QueryRow(ctx, `SELECT ip, user_agent FROM demo_access_uses WHERE link_id = $1 AND outcome = 'granted' LIMIT 1`, link.ID).Scan(&ip, &ua); err != nil || ip != "203.0.113.7" || ua != "TestAgent/1" {
		t.Fatalf("audit row ip=%q ua=%q err=%v", ip, ua, err)
	}
}

// Ten simultaneous redemptions of a two-use link: exactly two succeed.
func TestDemoAccess_ConcurrentRedemptionsNeverExceedMaxUses(t *testing.T) {
	f := newDemoFixture(t)
	token, link, _ := f.mint(t, "race", 2, time.Hour)

	var ok, exhausted, other int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := f.svc.Redeem(context.Background(), token, "198.51.100.1", "race")
			switch {
			case err == nil:
				atomic.AddInt32(&ok, 1)
			case errors.Is(err, platform.ErrDemoLinkExhausted):
				atomic.AddInt32(&exhausted, 1)
			default:
				atomic.AddInt32(&other, 1)
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()
	if ok != 2 || exhausted != 8 || other != 0 {
		t.Fatalf("ok=%d exhausted=%d other=%d, want 2/8/0", ok, exhausted, other)
	}
	if n := f.usedCount(t, link.ID); n != 2 {
		t.Fatalf("used_count = %d, want 2", n)
	}
}

func TestDemoAccess_ExpiredLinkIsRefusedAndKeepsItsUses(t *testing.T) {
	f := newDemoFixture(t)
	token, link, _ := f.mint(t, "expiring", 2, time.Hour)
	if _, err := f.pool.Exec(context.Background(), `UPDATE demo_access_links SET expires_at = now() - interval '1 minute' WHERE id = $1`, link.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Redeem(context.Background(), token, "", ""); !errors.Is(err, platform.ErrDemoLinkExpired) {
		t.Fatalf("got %v, want ErrDemoLinkExpired", err)
	}
	if n := f.usedCount(t, link.ID); n != 0 {
		t.Fatalf("a refused attempt consumed a use: used_count = %d", n)
	}
	if got := f.outcomes(t, link.ID); got["expired"] != 1 {
		t.Fatalf("audit outcomes = %v", got)
	}
}

// Revoking stops the link and signs out the session it already opened.
func TestDemoAccess_RevokeStopsLinkAndSignsOutItsSessions(t *testing.T) {
	f := newDemoFixture(t)
	ctx := context.Background()
	token, link, _ := f.mint(t, "revokable", 2, time.Hour)
	if _, err := f.svc.Redeem(ctx, token, "", "ua"); err != nil {
		t.Fatal(err)
	}
	n, err := f.svc.Revoke(ctx, "revokable")
	if err != nil || n != 1 {
		t.Fatalf("Revoke = %d, %v", n, err)
	}
	if _, err := f.svc.Redeem(ctx, token, "", "ua"); !errors.Is(err, platform.ErrDemoLinkRevoked) {
		t.Fatalf("got %v, want ErrDemoLinkRevoked", err)
	}
	var live int
	if err := f.pool.QueryRow(ctx, `
		SELECT count(*) FROM sessions s JOIN demo_access_uses u ON u.session_id = s.id
		WHERE u.link_id = $1 AND s.revoked_at IS NULL`, link.ID).Scan(&live); err != nil || live != 0 {
		t.Fatalf("live sessions after revoke = %d (%v)", live, err)
	}
}

// Wrong, malformed and almost-right tokens all fail without touching a link.
func TestDemoAccess_UnknownTokensAreInvalid(t *testing.T) {
	f := newDemoFixture(t)
	token, link, _ := f.mint(t, "known", 2, time.Hour)
	for _, bad := range []string{"", "x", "bdm_", "bdm_notarealtoken", token + "x", token[:len(token)-1], "bdm_" + strings.ToUpper(strings.TrimPrefix(token, "bdm_")), "bdm_" + strings.ToLower(strings.TrimPrefix(token, "bdm_")), strings.Repeat("bdm_a", 100)} {
		if _, err := f.svc.Redeem(context.Background(), bad, "", ""); !errors.Is(err, platform.ErrDemoLinkInvalid) {
			t.Errorf("token %q: got %v, want ErrDemoLinkInvalid", bad, err)
		}
	}
	if n := f.usedCount(t, link.ID); n != 0 {
		t.Fatalf("bad tokens consumed uses: %d", n)
	}
}

// Only the SHA-256 of the token is stored, and nothing else holds it.
func TestDemoAccess_PlaintextTokenIsNeverStored(t *testing.T) {
	f := newDemoFixture(t)
	token, link, _ := f.mint(t, "hashed", 2, time.Hour)
	var hash string
	var any bool
	if err := f.pool.QueryRow(context.Background(), `
		SELECT token_hash, (to_jsonb(l)::text LIKE '%' || $2 || '%') FROM demo_access_links l WHERE id = $1`, link.ID, token).Scan(&hash, &any); err != nil {
		t.Fatal(err)
	}
	if hash == token || len(hash) != 64 || any {
		t.Fatalf("link row holds the plaintext token (hash=%q, anywhere=%v)", hash, any)
	}
	if !strings.HasPrefix(token, "bdm_") || len(token) < 40 {
		t.Fatalf("token %q is too short or lacks the prefix", token)
	}
}

// The role rules: links can only be minted for viewers, and a member promoted
// after minting is no longer reachable through the link.
func TestDemoAccess_OnlyViewersCanBeSignedIn(t *testing.T) {
	f := newDemoFixture(t)
	ctx := context.Background()

	// An existing admin can't be turned into a demo account or demoted by one.
	adminEmail := "admin-" + uuid.NewString()[:8] + "@demo-access.test"
	var adminID uuid.UUID
	if err := f.pool.QueryRow(ctx, `INSERT INTO users (email, status) VALUES ($1, 'active') RETURNING id`, adminEmail).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"admin", "member", "owner"} {
		if _, err := f.pool.Exec(ctx, `DELETE FROM organization_members WHERE user_id = $1`, adminID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.pool.Exec(ctx, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, $3)`, f.org, adminID, role); err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.svc.Mint(ctx, f.org, adminID, "nope", 2, time.Hour); !errors.Is(err, platform.ErrDemoNotViewer) {
			t.Errorf("Mint for %s: got %v, want ErrDemoNotViewer", role, err)
		}
		if _, err := f.svc.EnsureViewer(ctx, f.org, adminEmail, "x"); !errors.Is(err, platform.ErrDemoNotViewer) {
			t.Errorf("EnsureViewer for %s: got %v, want ErrDemoNotViewer", role, err)
		}
	}

	// Promotion after minting: the link stops working and keeps its uses.
	token, link, userID := f.mint(t, "promoted", 2, time.Hour)
	if _, err := f.pool.Exec(ctx, `UPDATE organization_members SET role = 'admin' WHERE user_id = $1 AND org_id = $2`, userID, f.org); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Redeem(ctx, token, "", ""); err == nil {
		t.Fatal("a link signed in a member who is no longer a viewer")
	}
	if n := f.usedCount(t, link.ID); n != 0 {
		t.Fatalf("used_count = %d, want 0", n)
	}
	// Removed from the workspace: also refused.
	token2, _, userID2 := f.mint(t, "removed", 2, time.Hour)
	if _, err := f.pool.Exec(ctx, `UPDATE organization_members SET deleted_at = now() WHERE user_id = $1`, userID2); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Redeem(ctx, token2, "", ""); err == nil {
		t.Fatal("a link signed in a removed member")
	}
}

// Three links are independent: using one up doesn't touch the others.
func TestDemoAccess_LinksAreIndependent(t *testing.T) {
	f := newDemoFixture(t)
	ctx := context.Background()
	a, _, _ := f.mint(t, "a", 2, time.Hour)
	b, linkB, _ := f.mint(t, "b", 2, time.Hour)
	for i := 0; i < 2; i++ {
		if _, err := f.svc.Redeem(ctx, a, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.svc.Redeem(ctx, a, "", ""); !errors.Is(err, platform.ErrDemoLinkExhausted) {
		t.Fatalf("a: %v", err)
	}
	if _, err := f.svc.Redeem(ctx, b, "", ""); err != nil {
		t.Fatalf("b was affected by a: %v", err)
	}
	if n := f.usedCount(t, linkB.ID); n != 1 {
		t.Fatalf("b used_count = %d, want 1", n)
	}
}

// Through the HTTP handler and the real Authenticate middleware: the session a
// link returns can read and ask but cannot change anything, whatever the token
// claims.
func TestDemoAccess_HTTPSessionIsReadOnly(t *testing.T) {
	f := newDemoFixture(t)
	token, _, _ := f.mint(t, "http", 2, time.Hour)
	h := dochttp.NewDemoAccessHandler(f.svc)

	redeem := func() (int, map[string]any) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/demo-access", strings.NewReader(`{"token":"`+token+`"}`))
		req.RemoteAddr = "192.0.2.10:5555"
		rec := httptest.NewRecorder()
		h.Redeem(rec, req)
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body
	}

	code, body := redeem()
	if code != http.StatusOK {
		t.Fatalf("first redeem = %d %v", code, body)
	}
	data, _ := body["data"].(map[string]any)
	access, _ := data["access_token"].(string)
	if access == "" || data["role"] != "viewer" {
		t.Fatalf("session payload = %v", data)
	}
	redeem()
	code, body = redeem()
	errObj, _ := body["error"].(map[string]any)
	if code != http.StatusForbidden || errObj["code"] != "DEMO_LINK_EXHAUSTED" {
		t.Fatalf("third redeem = %d %v, want 403 DEMO_LINK_EXHAUSTED", code, body)
	}
	if msg, _ := errObj["message"].(string); !strings.Contains(msg, "maximum number of times") {
		t.Fatalf("message %q isn't a clear refusal", msg)
	}

	m := middleware.NewAuthMiddleware(f.jwt, &postgres.Client{Pool: f.pool}, nil)
	ok := m.Authenticate(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	call := func(method, path string) int {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", "Bearer "+access)
		rec := httptest.NewRecorder()
		ok.ServeHTTP(rec, req)
		return rec.Code
	}
	for _, c := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/api/v1/documents", http.StatusOK},
		{http.MethodPost, "/api/v1/search/ask", http.StatusOK},
		{http.MethodPost, "/api/v1/documents/upload", http.StatusForbidden},
		{http.MethodDelete, "/api/v1/documents/" + uuid.NewString(), http.StatusForbidden},
		{http.MethodPost, "/api/v1/billing/checkout", http.StatusForbidden},
		{http.MethodPut, "/api/v1/security/settings", http.StatusForbidden},
	} {
		if got := call(c.method, c.path); got != c.want {
			t.Errorf("%s %s = %d, want %d", c.method, c.path, got, c.want)
		}
	}
}

// A link minted with ttl 0 never expires by time: the row stores 'infinity',
// redemption succeeds regardless of elapsed time, and the link is spent by
// its three uses (the new default) rather than a clock.
func TestDemoAccess_NeverExpiringLinkWorksThreeTimes(t *testing.T) {
	f := newDemoFixture(t)
	ctx := context.Background()
	// maxUses 0 takes the default (three), ttl 0 means never expires.
	token, link, userID := f.mint(t, "forever", 0, platform.DemoLinkNeverExpires)
	if link.MaxUses != 3 || !link.ExpiresAt.IsZero() {
		t.Fatalf("minted link max_uses=%d expires_at=%v, want 3 and never", link.MaxUses, link.ExpiresAt)
	}
	var dbExpiry string
	if err := f.pool.QueryRow(ctx, `SELECT expires_at::text FROM demo_access_links WHERE id = $1`, link.ID).Scan(&dbExpiry); err != nil {
		t.Fatal(err)
	}
	if dbExpiry != "infinity" {
		t.Fatalf("stored expires_at = %q, want infinity", dbExpiry)
	}
	for i := 1; i <= 3; i++ {
		res, err := f.svc.Redeem(ctx, token, "203.0.113.9", "TestAgent/1")
		if err != nil {
			t.Fatalf("use %d: %v", i, err)
		}
		if res.UserID != userID {
			t.Fatalf("use %d: wrong user", i)
		}
	}
	if _, err := f.svc.Redeem(ctx, token, "203.0.113.9", "TestAgent/1"); !errors.Is(err, platform.ErrDemoLinkExhausted) {
		t.Fatalf("fourth use: got %v, want ErrDemoLinkExhausted", err)
	}
	got := f.outcomes(t, link.ID)
	if got["granted"] != 3 || got["exhausted"] != 1 {
		t.Fatalf("audit outcomes = %v, want 3 granted + 1 exhausted", got)
	}
}

// List renders a never-expiring link's expires_at as the zero time and the
// operator command reports "never" rather than a 01-01-0001 timestamp.
func TestDemoAccess_ListMapsInfinityToZeroTime(t *testing.T) {
	f := newDemoFixture(t)
	token, link, _ := f.mint(t, "listed", 1, platform.DemoLinkNeverExpires)
	links, err := f.svc.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range links {
		if l.ID == link.ID && !l.ExpiresAt.IsZero() {
			t.Fatalf("listed expires_at = %v, want the zero time", l.ExpiresAt)
		}
	}
	_ = token
}
