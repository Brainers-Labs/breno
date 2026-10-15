package platformadmin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/billing"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/infrastructure/database/postgres/postgrestest"
	"company-brain/api/internal/security"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func setup(t *testing.T) (*Service, *pgxpool.Pool) {
	t.Helper()
	pool := postgrestest.Pool(t)
	cipher, err := security.NewCipher("test-credential-key-not-for-any-real-deployment")
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(pool, pool, cipher, nil)
	svc.SetBilling(billing.NewService(pool))
	return svc, pool
}

func newAdmin(t *testing.T, svc *Service, role string) (Admin, string) {
	t.Helper()
	email := fmt.Sprintf("admin-%s@example.test", uuid.NewString()[:8])
	id, pw, err := svc.CreateAdmin(context.Background(), email, "Test Admin", role)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = svc.pool.Exec(context.Background(), `DELETE FROM platform_admins WHERE id = $1`, id) })
	return Admin{ID: id, Email: email, Role: role}, pw
}

// signIn takes an administrator all the way to a session, enrolling a second factor on the way.
func signIn(t *testing.T, svc *Service, email, pw string) (token, secret string) {
	t.Helper()
	ctx := context.Background()
	c, err := svc.Login(ctx, email, pw, "203.0.113.7", "test")
	if err != nil || c.Purpose != "enroll" {
		t.Fatalf("login: %v %v", c, err)
	}
	secret, _, err = svc.EnrolStart(ctx, c.Token)
	if err != nil {
		t.Fatal(err)
	}
	code, _ := security.TOTPCode(secret, time.Now())
	_, token, _, codes, err := svc.EnrolConfirm(ctx, c.Token, code)
	if err != nil || len(codes) != 10 {
		t.Fatalf("enrol: %v (%d recovery codes)", err, len(codes))
	}
	return token, secret
}

func TestSignInRequiresASecondFactorAndLocksAfterFailures(t *testing.T) {
	svc, _ := setup(t)
	ctx := context.Background()
	a, pw := newAdmin(t, svc, RoleViewer)

	// a wrong password, and an unknown account, look the same
	if _, err := svc.Login(ctx, a.Email, "wrong-password", "", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password: %v", err)
	}
	if _, err := svc.Login(ctx, "nobody@example.test", "x", "", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unknown account: %v", err)
	}

	// the password alone never yields a session
	c, err := svc.Login(ctx, a.Email, pw, "", "")
	if err != nil || c.Purpose != "enroll" {
		t.Fatalf("first login should ask to enrol: %v %v", c, err)
	}
	if _, _, _, err := svc.VerifyMFA(ctx, c.Token, "123456"); !errors.Is(err, ErrChallenge) {
		t.Fatalf("an enrol challenge must not verify as a sign-in: %v", err)
	}

	token, secret := signIn(t, svc, a.Email, pw)
	if _, _, err := svc.Authenticate(ctx, token); err != nil {
		t.Fatalf("session should work: %v", err)
	}

	// second sign-in asks for the code; a wrong one fails, the right one works
	c, _ = svc.Login(ctx, a.Email, pw, "", "")
	if c.Purpose != "mfa" {
		t.Fatalf("purpose = %q, want mfa", c.Purpose)
	}
	if _, _, _, err := svc.VerifyMFA(ctx, c.Token, "000000"); !errors.Is(err, ErrCode) {
		t.Fatalf("wrong code: %v", err)
	}
	code, _ := security.TOTPCode(secret, time.Now())
	if _, _, _, err := svc.VerifyMFA(ctx, c.Token, code); err != nil {
		t.Fatalf("right code: %v", err)
	}

	// five wrong passwords lock the account, even for the right one
	for i := 0; i < maxFailedLogins; i++ {
		_, _ = svc.Login(ctx, a.Email, "wrong-password", "", "")
	}
	if _, err := svc.Login(ctx, a.Email, pw, "", ""); !errors.Is(err, ErrLocked) {
		t.Fatalf("after %d failures the account must be locked: %v", maxFailedLogins, err)
	}
}

func TestRecoveryCodeWorksOnce(t *testing.T) {
	svc, _ := setup(t)
	ctx := context.Background()
	a, pw := newAdmin(t, svc, RoleViewer)
	c, _ := svc.Login(ctx, a.Email, pw, "", "")
	secret, _, _ := svc.EnrolStart(ctx, c.Token)
	code, _ := security.TOTPCode(secret, time.Now())
	_, _, _, codes, err := svc.EnrolConfirm(ctx, c.Token, code)
	if err != nil {
		t.Fatal(err)
	}
	c, _ = svc.Login(ctx, a.Email, pw, "", "")
	if _, _, _, err := svc.VerifyMFA(ctx, c.Token, codes[0]); err != nil {
		t.Fatalf("recovery code: %v", err)
	}
	c, _ = svc.Login(ctx, a.Email, pw, "", "")
	if _, _, _, err := svc.VerifyMFA(ctx, c.Token, codes[0]); !errors.Is(err, ErrCode) {
		t.Fatalf("a recovery code must not work twice: %v", err)
	}
}

func TestIdleAndSignedOutSessionsAreRefused(t *testing.T) {
	svc, pool := setup(t)
	ctx := context.Background()
	a, pw := newAdmin(t, svc, RoleViewer)
	token, secret := signIn(t, svc, a.Email, pw)
	_, sid, err := svc.Authenticate(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE platform_admin_sessions SET last_seen_at = now() - interval '31 minutes' WHERE id = $1`, sid); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Authenticate(ctx, token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("an idle session must be refused: %v", err)
	}
	c, _ := svc.Login(ctx, a.Email, pw, "", "")
	totp, _ := security.TOTPCode(secret, time.Now())
	_, token2, _, err := svc.VerifyMFA(ctx, c.Token, totp)
	if err != nil {
		t.Fatal(err)
	}
	_, sid2, _ := svc.Authenticate(ctx, token2)
	svc.Logout(ctx, sid2)
	if _, _, err := svc.Authenticate(ctx, token2); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("a signed-out session must be refused: %v", err)
	}
}

func TestAuditIsAppendOnly(t *testing.T) {
	svc, pool := setup(t)
	ctx := context.Background()
	svc.Audit(ctx, AuditEntry{AdminEmail: "x@example.test", Action: "test.audit"})
	if _, err := pool.Exec(ctx, `UPDATE platform_admin_audit SET action = 'edited' WHERE action = 'test.audit'`); err == nil {
		t.Fatal("an audit row must not be editable")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM platform_admin_audit WHERE action = 'test.audit'`); err == nil {
		t.Fatal("an audit row must not be deletable")
	}
	if _, err := pool.Exec(ctx, `TRUNCATE platform_admin_audit`); err == nil {
		t.Fatal("the audit must not be truncatable")
	}
}

// The read role can look at the views and at nothing else: this is the property
// the portal's safety rests on.
func TestPlatformRoleReadsViewsOnly(t *testing.T) {
	_, pool := setup(t)
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE brainers_platform`); err != nil {
		t.Skipf("cannot assume the platform role here: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT count(*) FROM platform_workspaces_v`); err != nil {
		t.Fatalf("the role must read the views: %v", err)
	}
	for _, table := range []string{"documents", "users", "organizations", "coin_ledger", "authentication_events", "event_dlq"} {
		tx2, _ := pool.Begin(ctx)
		_, _ = tx2.Exec(ctx, `SET LOCAL ROLE brainers_platform`)
		_, err := tx2.Exec(ctx, `SELECT 1 FROM `+table+` LIMIT 1`)
		_ = tx2.Rollback(ctx)
		if err == nil {
			t.Errorf("the platform role must not read %s directly", table)
		}
	}
}

// Nothing in the read model is document text, an answer or a payload.
func TestViewsExposeNoContentColumns(t *testing.T) {
	_, pool := setup(t)
	rows, err := pool.Query(context.Background(), `SELECT table_name, column_name FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name LIKE 'platform\_%\_v'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	banned := []string{"content", "payload", "password", "secret", "token", "body", "text", "prompt", "answer", "storage_path"}
	n := 0
	for rows.Next() {
		var table, col string
		_ = rows.Scan(&table, &col)
		n++
		for _, b := range banned {
			if strings.Contains(strings.ToLower(col), b) {
				t.Errorf("%s.%s looks like content or a secret; the read model is metadata and aggregates only", table, col)
			}
		}
	}
	if n == 0 {
		t.Fatal("no platform views found")
	}
}

func router(svc *Service) http.Handler {
	r := chi.NewRouter()
	h := NewHandler(svc, nil)
	r.Route("/platform-admin", h.Routes)
	r.Post("/contact", h.PublicContact)
	return r
}

func call(t *testing.T, h http.Handler, method, path, token string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func newOrg(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := pool.Exec(context.Background(), `INSERT INTO organizations (id, name) VALUES ($1, $2)`, id, "Portal Test Org "+id.String()[:6]); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, id) })
	return id
}

func TestViewersLookButCannotActAndOperatorsNeedAReasonAndTheirCode(t *testing.T) {
	svc, pool := setup(t)
	h := router(svc)
	org := newOrg(t, pool)
	ctx := context.Background()

	viewer, vpw := newAdmin(t, svc, RoleViewer)
	vtok, _ := signIn(t, svc, viewer.Email, vpw)
	op, opw := newAdmin(t, svc, RoleOperator)
	otok, osecret := signIn(t, svc, op.Email, opw)
	// clear the must-change flag the way a real first sign-in would
	if _, err := pool.Exec(ctx, `UPDATE platform_admins SET must_change_password = FALSE WHERE id IN ($1, $2)`, viewer.ID, op.ID); err != nil {
		t.Fatal(err)
	}

	if code, _ := call(t, h, "GET", "/platform-admin/overview", "", nil); code != 401 {
		t.Fatalf("no token must be 401, got %d", code)
	}
	if code, _ := call(t, h, "GET", "/platform-admin/overview", vtok, nil); code != 200 {
		t.Fatalf("a viewer may look, got %d", code)
	}
	path := "/platform-admin/workspaces/" + org.String() + "/suspend"
	if code, _ := call(t, h, "POST", path, vtok, map[string]any{"reason": "a good long reason", "totp_code": "000000"}); code != 403 {
		t.Fatalf("a viewer must not act, got %d", code)
	}
	if code, _ := call(t, h, "POST", path, otok, map[string]any{"reason": "short", "totp_code": "000000"}); code != 400 {
		t.Fatalf("a reason under 10 characters must be refused, got %d", code)
	}
	if code, _ := call(t, h, "POST", path, otok, map[string]any{"reason": "a good long reason", "totp_code": "000000"}); code != 401 {
		t.Fatalf("a wrong second-factor code must be refused, got %d", code)
	}
	var suspended bool
	_ = pool.QueryRow(ctx, `SELECT suspended_at IS NOT NULL FROM organizations WHERE id = $1`, org).Scan(&suspended)
	if suspended {
		t.Fatal("a refused request must not have suspended anything")
	}

	code, _ := security.TOTPCode(osecret, time.Now())
	if status, body := call(t, h, "POST", path, otok, map[string]any{"reason": "abuse reported by the owner", "totp_code": code}); status != 200 {
		t.Fatalf("a valid suspend failed: %d %v", status, body)
	}
	_ = pool.QueryRow(ctx, `SELECT suspended_at IS NOT NULL FROM organizations WHERE id = $1`, org).Scan(&suspended)
	if !suspended {
		t.Fatal("the workspace should be suspended")
	}

	rows, err := svc.AuditList(ctx, "workspace.suspend", 10, 0)
	if err != nil || len(rows) == 0 || rows[0].AdminEmail != op.Email || rows[0].TargetID != org.String() {
		t.Fatalf("the suspension must be in the audit with who did it: %v %v", rows, err)
	}
}

func TestOperatorCanGrantCoinsOnceAndTheLedgerNamesThem(t *testing.T) {
	svc, pool := setup(t)
	h := router(svc)
	org := newOrg(t, pool)
	ctx := context.Background()
	op, pw := newAdmin(t, svc, RoleOperator)
	tok, secret := signIn(t, svc, op.Email, pw)
	_, _ = pool.Exec(ctx, `UPDATE platform_admins SET must_change_password = FALSE WHERE id = $1`, op.ID)

	path := "/platform-admin/workspaces/" + org.String() + "/grant"
	req := uuid.NewString()
	for i := 0; i < 2; i++ { // a double click
		code, _ := security.TOTPCode(secret, time.Now())
		if status, body := call(t, h, "POST", path, tok, map[string]any{"coins": 250, "reason": "goodwill after an outage", "totp_code": code, "request_id": req}); status != 200 {
			t.Fatalf("grant %d: %d %v", i, status, body)
		}
	}
	bal, err := billing.NewService(pool).Balance(postgres.WithOrgID(ctx, org), org)
	if err != nil || bal != 250 {
		t.Fatalf("balance = %d (%v), want 250 (credited once)", bal, err)
	}
	var reason string
	_ = pool.QueryRow(ctx, `SELECT reason FROM coin_ledger WHERE org_id = $1 AND kind = 'grant'`, org).Scan(&reason)
	if !strings.Contains(reason, op.Email) || !strings.Contains(reason, "goodwill") {
		t.Fatalf("the ledger entry must name the operator and the reason, got %q", reason)
	}
}

func TestAnAdminWithTheOneTimePasswordCanOnlyChangeIt(t *testing.T) {
	svc, _ := setup(t)
	h := router(svc)
	a, pw := newAdmin(t, svc, RoleViewer)
	tok, _ := signIn(t, svc, a.Email, pw)
	if code, _ := call(t, h, "GET", "/platform-admin/overview", tok, nil); code != 403 {
		t.Fatalf("with the one-time password the portal must be closed, got %d", code)
	}
	if code, _ := call(t, h, "POST", "/platform-admin/change-password", tok, map[string]any{"current_password": pw, "new_password": "short"}); code != 400 {
		t.Fatalf("a weak password must be refused, got %d", code)
	}
	if code, _ := call(t, h, "POST", "/platform-admin/change-password", tok, map[string]any{"current_password": pw, "new_password": "a-much-longer-passphrase-1"}); code != 200 {
		t.Fatalf("a good password should be accepted, got %d", code)
	}
	if code, _ := call(t, h, "GET", "/platform-admin/overview", tok, nil); code != 200 {
		t.Fatalf("after changing it the portal opens, got %d", code)
	}
}

func TestContactFormIsStoredAndBotsAreDropped(t *testing.T) {
	svc, pool := setup(t)
	h := router(svc)
	tag := uuid.NewString()[:8]
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM contact_messages WHERE email LIKE $1`, "%"+tag+"%")
	})
	if code, _ := call(t, h, "POST", "/contact", "", map[string]any{"name": "A", "email": "a-" + tag + "@example.test", "message": "Hello, I would like to talk."}); code != 200 {
		t.Fatalf("contact: %d", code)
	}
	if code, _ := call(t, h, "POST", "/contact", "", map[string]any{"email": "bot-" + tag + "@example.test", "message": "buy my thing now please", "website": "http://spam"}); code != 200 {
		t.Fatalf("a bot gets the same answer: %d", code)
	}
	if code, _ := call(t, h, "POST", "/contact", "", map[string]any{"email": "not-an-email", "message": "long enough message"}); code != 400 {
		t.Fatalf("a bad email must be refused, got %d", code)
	}
	var n int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM contact_messages WHERE email LIKE $1`, "%"+tag+"%").Scan(&n)
	if n != 1 {
		t.Fatalf("one message should be stored (the bot's dropped), got %d", n)
	}
}

func TestMonitoringQueriesRunAgainstTheRealSchema(t *testing.T) {
	svc, pool := setup(t)
	org := newOrg(t, pool)
	ctx := context.Background()
	o := svc.Overview(ctx)
	if o.Totals == nil || o.Queues == nil {
		t.Fatalf("overview totals/queues missing: %+v", o)
	}
	if _, err := svc.Workspaces(ctx, "Portal Test", "", "active", 10, 0); err != nil {
		t.Fatalf("workspaces: %v", err)
	}
	w, err := svc.Workspace(ctx, org)
	if err != nil || w == nil || w["status"] != "active" {
		t.Fatalf("workspace detail: %v %v", w, err)
	}
	if _, err := svc.Users(ctx, "", 5, 0); err != nil {
		t.Fatalf("users: %v", err)
	}
	for name, fn := range map[string]func(context.Context) (row, error){"billing": svc.Billing, "ingestion": svc.Ingestion, "usage": svc.Usage, "security": svc.Security} {
		if _, err := fn(ctx); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := svc.Ledger(ctx, "", "purchase", 5, 0); err != nil {
		t.Errorf("ledger: %v", err)
	}
}

func TestQuantileInterpolatesBuckets(t *testing.T) {
	b := []bucket{{0.1, 50}, {0.5, 90}, {1, 100}}
	if p50 := quantile(0.5, b); p50 < 0.09 || p50 > 0.11 {
		t.Errorf("p50 = %v, want ~0.1", p50)
	}
	if p95 := quantile(0.95, b); p95 < 0.5 || p95 > 1 {
		t.Errorf("p95 = %v, want between 0.5 and 1", p95)
	}
	if quantile(0.5, nil) != 0 {
		t.Error("no buckets means zero")
	}
}

func TestAlertsTreatUpWithANoteAsUp(t *testing.T) {
	o := Overview{Health: map[string]any{"status": "degraded", "dependencies": map[string]any{
		"neo4j":    map[string]any{"status": "up (GDS missing)"},
		"postgres": map[string]any{"status": "up"},
		"redis":    map[string]any{"status": "down"},
	}}}
	got := alertsFrom(o)
	if len(got) != 1 || !strings.Contains(got[0].Title, "redis") {
		t.Fatalf("only the dependency that is actually down should alert, got %+v", got)
	}
}
