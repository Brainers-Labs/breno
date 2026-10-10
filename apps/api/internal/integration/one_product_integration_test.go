package integration

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/infrastructure/database/postgres"
	memDomain "company-brain/api/internal/intelligence/memory/domain"
	memInfra "company-brain/api/internal/intelligence/memory/infrastructure"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type team struct {
	org                   uuid.UUID
	owner, member, viewer uuid.UUID
}

// newTeam creates a workspace with an owner, a member and a viewer.
func newTeam(t *testing.T, pool *pgxpool.Pool) team {
	t.Helper()
	ctx := context.Background()
	tm := team{org: uuid.New(), owner: uuid.New(), member: uuid.New(), viewer: uuid.New()}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO organizations (id, name, plan) VALUES ($1, 'Team', 'team')`, tm.org)
	for role, id := range map[string]uuid.UUID{"owner": tm.owner, "member": tm.member, "viewer": tm.viewer} {
		exec(`INSERT INTO users (id, email) VALUES ($1, $2)`, id, id.String()+"@example.test")
		exec(`INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, $3)`, tm.org, id, role)
	}
	t.Cleanup(func() {
		c := context.Background()
		ids := []uuid.UUID{tm.owner, tm.member, tm.viewer}
		_, _ = pool.Exec(c, `DELETE FROM memory_records WHERE org_id = $1`, tm.org)
		_, _ = pool.Exec(c, `DELETE FROM organization_members WHERE org_id = $1`, tm.org)
		_, _ = pool.Exec(c, `DELETE FROM organizations WHERE id = $1`, tm.org)
		_, _ = pool.Exec(c, `DELETE FROM users WHERE id = ANY($1)`, ids)
	})
	return tm
}

func memRecord(org uuid.UUID, owner *uuid.UUID, scope, key string) *memDomain.MemoryRecord {
	now := time.Now()
	return &memDomain.MemoryRecord{
		ID: uuid.New(), OrgID: org, OwnerID: owner, Scope: scope,
		Layer: memDomain.LayerLongTerm, Key: key, Value: json.RawMessage(`"v"`),
		Status: memDomain.StatusObserved, Confidence: 1, CreatedAt: now, UpdatedAt: now, LastAccessedAt: now,
	}
}

// A private memory is visible only to its owner; workspace memories are
// visible to every member; maintenance sees everything.
func TestOneProduct_MemoryVisibility(t *testing.T) {
	pool := testPool(t)
	tm := newTeam(t, pool)
	repo := memInfra.NewPostgresMemoryRepository(pool)
	ctx := context.Background()

	mine := memRecord(tm.org, &tm.owner, memDomain.ScopePrivate, "commitment:owner-promise")
	shared := memRecord(tm.org, &tm.owner, memDomain.ScopeWorkspace, "fact:shared")
	for _, r := range []*memDomain.MemoryRecord{mine, shared} {
		if err := repo.SaveRecord(ctx, r); err != nil {
			t.Fatalf("save: %v", err)
		}
	}

	asOwner := memDomain.WithViewer(ctx, tm.owner)
	asMember := memDomain.WithViewer(ctx, tm.member)

	if _, err := repo.GetRecordByID(asOwner, tm.org, mine.ID); err != nil {
		t.Errorf("owner must see their private memory: %v", err)
	}
	if _, err := repo.GetRecordByID(asMember, tm.org, mine.ID); err == nil {
		t.Error("another member must not see a private memory")
	}
	if _, err := repo.GetRecordByID(ctx, tm.org, mine.ID); err == nil {
		t.Error("with no viewer, private memories must be hidden (fail closed)")
	}
	if _, err := repo.GetRecordByID(asMember, tm.org, shared.ID); err != nil {
		t.Errorf("members must see workspace memories: %v", err)
	}

	count := func(c context.Context) int {
		recs, err := repo.ListRecords(c, tm.org, memDomain.LayerLongTerm)
		if err != nil {
			t.Fatal(err)
		}
		return len(recs)
	}
	if got := count(asOwner); got != 2 {
		t.Errorf("owner list: got %d records, want 2", got)
	}
	if got := count(asMember); got != 1 {
		t.Errorf("member list: got %d records, want 1", got)
	}
	if got := count(memDomain.AsSystem(ctx)); got != 2 {
		t.Errorf("system list: got %d records, want 2", got)
	}

	// A member can neither overwrite nor delete the owner's private memory,
	// even knowing its key.
	hijack := memRecord(tm.org, &tm.member, memDomain.ScopeWorkspace, mine.Key)
	if err := repo.SaveRecord(asMember, hijack); !errors.Is(err, memDomain.ErrNotVisible) {
		t.Errorf("overwrite of another's private memory: err = %v, want ErrNotVisible", err)
	}
	_ = repo.DeleteRecord(asMember, tm.org, memDomain.LayerLongTerm, mine.Key)
	got, err := repo.GetRecordByID(asOwner, tm.org, mine.ID)
	if err != nil {
		t.Fatalf("owner's private memory was deleted by another member: %v", err)
	}
	if got.OwnerID == nil || *got.OwnerID != tm.owner || got.Scope != memDomain.ScopePrivate {
		t.Errorf("owner's private memory was modified: %+v", got)
	}
}

// Membership changes never touch the account itself, and the owner is
// protected until ownership is transferred.
func TestOneProduct_MembershipRules(t *testing.T) {
	pool := testPool(t)
	tm := newTeam(t, pool)
	users := platform.NewUserService(&postgres.Client{Pool: pool}, nil)
	ctx := context.Background()

	if err := users.UpdateRole(ctx, tm.member, tm.org, "owner"); !errors.Is(err, platform.ErrInvalidRole) {
		t.Errorf("promoting to owner via UpdateRole: err = %v, want ErrInvalidRole", err)
	}
	if err := users.UpdateRole(ctx, tm.owner, tm.org, "member"); !errors.Is(err, platform.ErrOwnerImmutable) {
		t.Errorf("demoting the owner: err = %v, want ErrOwnerImmutable", err)
	}
	if err := users.DeleteUser(ctx, tm.owner, tm.org, tm.member); !errors.Is(err, platform.ErrOwnerImmutable) {
		t.Errorf("removing the owner: err = %v, want ErrOwnerImmutable", err)
	}
	if err := users.UpdateRole(ctx, tm.viewer, tm.org, "admin"); err != nil {
		t.Errorf("promote viewer to admin: %v", err)
	}

	// Removing a member ends their membership, not their account.
	if err := users.DeleteUser(ctx, tm.member, tm.org, tm.owner); err != nil {
		t.Fatalf("remove member: %v", err)
	}
	var accountDeleted bool
	if err := pool.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM users WHERE id = $1`, tm.member).Scan(&accountDeleted); err != nil {
		t.Fatal(err)
	}
	if accountDeleted {
		t.Error("removing a member from a workspace deleted their whole account")
	}

	// Only the owner can transfer ownership; afterwards exactly one owner.
	if err := users.TransferOwnership(ctx, tm.org, tm.viewer, tm.viewer); !errors.Is(err, platform.ErrOwnerOnly) {
		t.Errorf("non-owner transfer: err = %v, want ErrOwnerOnly", err)
	}
	if err := users.TransferOwnership(ctx, tm.org, tm.owner, tm.viewer); err != nil {
		t.Fatalf("transfer: %v", err)
	}
	var owners int
	var newOwner uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT count(*), max(user_id::text)::uuid FROM organization_members
		WHERE org_id = $1 AND role = 'owner' AND deleted_at IS NULL`, tm.org).Scan(&owners, &newOwner); err != nil {
		t.Fatal(err)
	}
	if owners != 1 || newOwner != tm.viewer {
		t.Errorf("after transfer: %d owners (%s), want 1 (%s)", owners, newOwner, tm.viewer)
	}
}
