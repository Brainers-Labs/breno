package push

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Against Postgres (TEST_PG_DSN: a throwaway database with every migration),
// mirroring internal/routines/service_pg_test.go's setup pattern.

type pushEnv struct {
	pool                 *pgxpool.Pool
	svc                  *Service
	org                  uuid.UUID
	owner, admin, member uuid.UUID
}

func setupPush(t *testing.T) *pushEnv {
	t.Helper()
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN not set")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	e := &pushEnv{pool: pool, org: uuid.New(), owner: uuid.New(), admin: uuid.New(), member: uuid.New()}
	ctx := context.Background()
	exec := func(q string, args ...any) {
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations (id, name) VALUES ($1, 'Push Test Org')`, e.org)
	for _, u := range []uuid.UUID{e.owner, e.admin, e.member} {
		exec(`INSERT INTO users (id, email, name, password_hash, status) VALUES ($1, $2, 'U', 'x', 'active')`, u, u.String()+"@example.com")
	}
	exec(`INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, 'owner'), ($1, $3, 'admin'), ($1, $4, 'member')`,
		e.org, e.owner, e.admin, e.member)

	// No APNs/FCM configured: this env exercises the registry and role
	// resolution, not real delivery (see apns_test.go/fcm_test.go for that).
	e.svc = NewService(pool, Config{}, slog.Default())
	return e
}

func TestRegisterDeviceUpsertsByToken(t *testing.T) {
	e := setupPush(t)
	ctx := context.Background()

	if err := e.svc.RegisterDevice(ctx, e.owner, PlatformIOS, "tok-1"); err != nil {
		t.Fatal(err)
	}
	var userID uuid.UUID
	var platform string
	if err := e.pool.QueryRow(ctx, `SELECT user_id, platform FROM device_tokens WHERE token = $1`, "tok-1").Scan(&userID, &platform); err != nil {
		t.Fatal(err)
	}
	if userID != e.owner || platform != "ios" {
		t.Fatalf("got user=%s platform=%s, want owner/ios", userID, platform)
	}

	// The same physical device reinstalled under a different account: the
	// token is reassigned, not duplicated.
	if err := e.svc.RegisterDevice(ctx, e.admin, PlatformAndroid, "tok-1"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM device_tokens WHERE token = $1`, "tok-1").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected exactly one row for a re-registered token, got %d", count)
	}
	if err := e.pool.QueryRow(ctx, `SELECT user_id, platform FROM device_tokens WHERE token = $1`, "tok-1").Scan(&userID, &platform); err != nil {
		t.Fatal(err)
	}
	if userID != e.admin || platform != "android" {
		t.Fatalf("got user=%s platform=%s, want admin/android after reassignment", userID, platform)
	}
}

func TestUnregisterDeviceIsScopedToOwner(t *testing.T) {
	e := setupPush(t)
	ctx := context.Background()

	if err := e.svc.RegisterDevice(ctx, e.owner, PlatformIOS, "tok-2"); err != nil {
		t.Fatal(err)
	}

	// Someone else's user_id can't remove this device by guessing the token.
	if err := e.svc.UnregisterDevice(ctx, e.admin, "tok-2"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM device_tokens WHERE token = $1`, "tok-2").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatal("expected the device to survive an unregister call from a different user")
	}

	if err := e.svc.UnregisterDevice(ctx, e.owner, "tok-2"); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM device_tokens WHERE token = $1`, "tok-2").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("expected the owner's own unregister call to remove the device")
	}
}

func TestSendToUserIsNoopWithoutConfiguredSenders(t *testing.T) {
	e := setupPush(t)
	if err := e.svc.RegisterDevice(context.Background(), e.owner, PlatformIOS, "tok-3"); err != nil {
		t.Fatal(err)
	}
	sent, err := e.svc.SendToUser(context.Background(), e.owner, Notification{Title: "Hi", Body: "there"})
	if err != nil {
		t.Fatal(err)
	}
	if sent != 0 {
		t.Fatalf("expected 0 sent with no APNs/FCM configured, got %d", sent)
	}
}

func TestApproversInRolesExcludesSoftDeletedAndOtherOrgs(t *testing.T) {
	e := setupPush(t)
	ctx := context.Background()

	otherOrg := uuid.New()
	deletedAdmin := uuid.New()
	otherOrgOwner := uuid.New()
	exec := func(q string, args ...any) {
		if _, err := e.pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations (id, name) VALUES ($1, 'Other Org')`, otherOrg)
	for _, u := range []uuid.UUID{deletedAdmin, otherOrgOwner} {
		exec(`INSERT INTO users (id, email, name, password_hash, status) VALUES ($1, $2, 'U', 'x', 'active')`, u, u.String()+"@example.com")
	}
	exec(`INSERT INTO organization_members (org_id, user_id, role, deleted_at) VALUES ($1, $2, 'admin', now())`, e.org, deletedAdmin)
	exec(`INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, 'owner')`, otherOrg, otherOrgOwner)

	ids, err := e.svc.approversInRoles(ctx, e.org, []string{"owner", "admin"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[uuid.UUID]bool{}
	for _, id := range ids {
		got[id] = true
	}
	if !got[e.owner] || !got[e.admin] {
		t.Fatalf("expected owner and admin in %v", ids)
	}
	if got[e.member] {
		t.Fatal("a plain member must not be resolved for owner|admin roles")
	}
	if got[deletedAdmin] {
		t.Fatal("a soft-deleted membership must not be resolved")
	}
	if got[otherOrgOwner] {
		t.Fatal("another organization's owner must not be resolved")
	}
}

func TestNotifyRequestedIncludesSelfApprovingRequester(t *testing.T) {
	e := setupPush(t)
	// Not configured for real delivery, but must resolve without error even
	// when the requester (not an approver-role holder) is included via
	// requesterMayApprove.
	stranger := uuid.New()
	err := e.svc.NotifyRequested(context.Background(), e.org, []string{"owner"}, &stranger, true, "Needs your approval: test")
	if err != nil {
		t.Fatal(err)
	}
}
