package integration

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"company-brain/api/internal/compliance"
)

// TestGDPR_ExportAndErase is the H5.5 acceptance test: a user's data can be
// exported (access request) and then erased (right to be forgotten), with
// erasure anonymizing PII rather than breaking referential integrity, and
// both operations org-scoped.
func TestGDPR_ExportAndErase(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	svc := compliance.NewService(pool)

	orgID := uuid.New()
	userID := uuid.New()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DELETE FROM authentication_events WHERE user_id=$1", userID)
		_, _ = pool.Exec(ctx, "DELETE FROM organization_members WHERE user_id=$1", userID)
		_, _ = pool.Exec(ctx, "DELETE FROM users WHERE id=$1", userID)
		_, _ = pool.Exec(ctx, "DELETE FROM organizations WHERE id=$1", orgID)
	})

	// Seed an org, a user, membership, and an auth event with PII.
	mustExec(t, pool, `INSERT INTO organizations (id,name) VALUES ($1,'DSR Org')`, orgID)
	mustExec(t, pool, `INSERT INTO users (id,email,name,password_hash,status) VALUES ($1,'jane@example.com','Jane Doe','hash','active')`, userID)
	mustExec(t, pool, `INSERT INTO organization_members (org_id,user_id,role) VALUES ($1,$2,'member')`, orgID, userID)
	mustExec(t, pool, `INSERT INTO authentication_events (user_id,event_type,email,ip_address) VALUES ($1,'Login Success','jane@example.com','10.0.0.1')`, userID)

	// Export must include the profile.
	export, err := svc.ExportUser(ctx, orgID, userID)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	profile, _ := export["profile"].(map[string]interface{})
	if profile["email"] != "jane@example.com" {
		t.Fatalf("export missing profile email, got %v", export["profile"])
	}

	// A different org cannot export this user.
	if _, err := svc.ExportUser(ctx, uuid.New(), userID); err == nil {
		t.Error("cross-org export should be denied")
	}

	// Erase, then verify PII is anonymized.
	if err := svc.EraseUser(ctx, orgID, userID); err != nil {
		t.Fatalf("erase: %v", err)
	}
	var email, name, status string
	if err := pool.QueryRow(ctx, `SELECT email, name, status FROM users WHERE id=$1`, userID).Scan(&email, &name, &status); err != nil {
		t.Fatalf("post-erase read: %v", err)
	}
	if email == "jane@example.com" || name == "Jane Doe" || status != "erased" {
		t.Errorf("PII not erased: email=%q name=%q status=%q", email, name, status)
	}
	// The auth event is retained (forensics) but its email is scrubbed.
	var evtEmail string
	_ = pool.QueryRow(ctx, `SELECT email FROM authentication_events WHERE user_id=$1 LIMIT 1`, userID).Scan(&evtEmail)
	if evtEmail == "jane@example.com" {
		t.Error("auth event PII was not scrubbed on erasure")
	}
}

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...interface{}) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("seed exec: %v", err)
	}
}

// seedOrg creates the workspace a test's rows belong to. Since migration 097
// every table carrying org_id has a foreign key to organizations with ON DELETE
// CASCADE, so a test that invents an org id is testing a state the database
// will not accept — and a background sweep would collect it. Cleanup cascades.
func seedOrg(t *testing.T, pool *pgxpool.Pool, name string) uuid.UUID {
	t.Helper()
	org := uuid.New()
	mustExec(t, pool, `INSERT INTO organizations (id, name) VALUES ($1, $2)`, org, name)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, org)
	})
	return org
}
