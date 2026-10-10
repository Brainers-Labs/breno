package workspacesecurity

// Self-service account deletion (DELETE /me), against Postgres.
//
// The two collaborators are the real ones — lifecycle for the private-item
// purge, compliance for the anonymisation — because the claim being tested is
// end to end: that a person can leave and take their private things, that the
// workspace keeps what is the workspace's, and that every way back into the
// account is closed on the way out. A fake eraser would let this test pass
// while sessions stayed alive.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"company-brain/api/internal/application/lifecycle"
	"company-brain/api/internal/compliance"
	"company-brain/api/internal/governance/actionpolicy"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/infrastructure/storage/local"
	"company-brain/api/internal/shared/httpx"

	"github.com/google/uuid"
)

type accountEnv struct {
	*testEnv
	svc *Service
}

func newAccountEnv(t *testing.T) *accountEnv {
	t.Helper()
	e := newTestEnv(t)
	files := local.NewLocalStorage(e.dir)
	items := lifecycle.NewService(&postgres.Client{Pool: e.pool}, nil)
	items.SetFileStore(files)
	e.svc.SetAccountDeps(AccountDeps{Items: items, Erase: compliance.NewService(e.pool)})
	return &accountEnv{testEnv: e, svc: e.svc}
}

func actorFor(org, user uuid.UUID) httpx.Actor {
	return httpx.Actor{OrgID: org, UserID: user, SessionID: uuid.New(), Role: actionpolicy.RoleOwner}
}

// TestAccountSweepCoversEveryUserReference is the contract account.go's header
// promises: every column in the schema that points at users is either CASCADE
// (the row was the person's, so the sweep deletes it), SET NULL (only the
// attribution was, so the sweep clears it and the workspace item stays), or the
// one documented exception. A new table pointing at users with any other rule
// would leave rows naming a person who is gone, so it fails here by name.
func TestAccountSweepCoversEveryUserReference(t *testing.T) {
	e := newAccountEnv(t)
	refs, err := e.svc.userReferences(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) == 0 {
		t.Fatal("no references to users found — the catalog query, not the schema, is what broke")
	}
	var (
		sawException bool
		unhandled    []string
	)
	for _, r := range refs {
		key := r.Table + "." + r.Column
		if key == userRefException {
			sawException = true
			continue
		}
		switch r.DeleteRule {
		case "CASCADE", "SET NULL":
		default:
			unhandled = append(unhandled, key+" ("+r.DeleteRule+")")
		}
	}
	if !sawException {
		t.Errorf("%s no longer references users — the exception in account.go is stale and the membership sweep in DeleteAccount is dead code", userRefException)
	}
	if len(unhandled) > 0 {
		t.Errorf("these columns reference users with a rule the sweep does not apply: %s\n"+
			"give each one ON DELETE CASCADE or SET NULL (migrations/postgres), or add it to the exception list in account.go with a reason",
			strings.Join(unhandled, ", "))
	}
}

// TestUserStoragePathsFollowCascadeOnly: a stored file goes when the row that
// names it goes. documents.created_by is SET NULL — the document survives in
// the workspace with its attribution cleared — so its original must not be
// deleted out from under the workspace; export and import jobs cascade, so
// their archives and spools must.
func TestUserStoragePathsFollowCascadeOnly(t *testing.T) {
	e := newAccountEnv(t)
	ctx := context.Background()
	org := e.seedOrg(t, "Files And Ownership")
	user := e.seedUser(t, "keeper@example.com")

	docID := uuid.New()
	e.execOrg(t, org, `INSERT INTO documents (id, org_id, title, content_hash, status, storage_path, created_by, visibility)
		VALUES ($1, $2, 'Shared note', $3, 'uploaded', $4, $5, 'workspace')`,
		docID, org, "hash-"+docID.String(), "originals/"+docID.String()+".txt", user)
	e.exec(t, `INSERT INTO export_jobs (org_id, requested_by, scope, storage_path) VALUES ($1, $2, 'personal', $3)`,
		org, user, "exports/"+org.String()+"/mine.zip")
	e.exec(t, `INSERT INTO import_jobs (org_id, requested_by, storage_path) VALUES ($1, $2, $3)`,
		org, user, "imports/"+org.String()+"/mine.zip")

	paths, err := e.svc.userStoragePaths(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(paths, " ")
	if strings.Contains(joined, "originals/") {
		t.Errorf("the shared document's original is queued for deletion even though the document stays: %v", paths)
	}
	for _, want := range []string{"exports/", "imports/"} {
		if !strings.Contains(joined, want) {
			t.Errorf("the account's own %s archive is not queued for deletion: %v", want, paths)
		}
	}
}

// TestDeleteAccount covers the whole act: private items go with their derived
// rows, workspace items stay with no owner, memberships end, every way in —
// sessions, OAuth grants, MCP tokens, push tokens — is closed, the account row
// is anonymised rather than deleted, and a receipt records it.
func TestDeleteAccount(t *testing.T) {
	e := newAccountEnv(t)
	ctx := context.Background()
	org := e.seedOrg(t, "Acme")
	other := e.seedOrg(t, "Beta") // a workspace they already left
	leaver := e.seedUser(t, "leaver@example.com")
	colleague := e.seedUser(t, "colleague@example.com")

	for _, o := range []uuid.UUID{org, other} {
		e.exec(t, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, 'member')`, o, leaver)
	}
	// The colleague owns both, so the leaver is never a sole owner.
	for _, o := range []uuid.UUID{org, other} {
		e.exec(t, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, 'owner')`, o, colleague)
	}

	privDoc, sharedDoc := uuid.New(), uuid.New()
	e.execOrg(t, org, `INSERT INTO documents (id, org_id, title, content_hash, status, created_by, visibility)
		VALUES ($1, $2, 'My private note', $3, 'uploaded', $4, 'private')`,
		privDoc, org, "hash-"+privDoc.String(), leaver)
	e.execOrg(t, org, `INSERT INTO documents (id, org_id, title, content_hash, status, created_by, visibility)
		VALUES ($1, $2, 'Team runbook', $3, 'uploaded', $4, 'workspace')`,
		sharedDoc, org, "hash-"+sharedDoc.String(), leaver)
	// A row in a workspace they already left: still theirs, still swept. It is
	// seeded under that workspace's own context — the sweep reaches it because
	// DeleteAccount runs the purge once per membership, and a fixture could not
	// plant it any other way either.
	leftDoc := uuid.New()
	e.execOrg(t, other, `INSERT INTO documents (id, org_id, title, content_hash, status, created_by, visibility)
		VALUES ($1, $2, 'Old note', $3, 'uploaded', $4, 'private')`,
		leftDoc, other, "hash-"+leftDoc.String(), leaver)
	e.exec(t, `UPDATE organization_members SET deleted_at = NOW() WHERE org_id = $1 AND user_id = $2`, other, leaver)

	// Derived rows on the private item, which the Phase 4 purge has to take
	// with it, and the ways back into the account.
	e.execOrg(t, org, `INSERT INTO evidence (id, doc_id, extracted_text) VALUES ($1, $2, 'q')`, uuid.New(), privDoc)
	session := uuid.New()
	e.exec(t, `INSERT INTO sessions (id, user_id, refresh_token, expires_at, last_activity)
		VALUES ($1, $2, $3, NOW() + INTERVAL '1 day', NOW())`, session, leaver, "rt-"+session.String())
	e.exec(t, `INSERT INTO device_tokens (user_id, platform, token) VALUES ($1, 'ios', $2)`, leaver, "push-"+leaver.String())
	e.exec(t, `INSERT INTO mcp_access_tokens (org_id, user_id, name, token_hash) VALUES ($1, $2, 'Claude', $3)`, org, leaver, "tok-"+leaver.String())
	e.execOrg(t, org, `INSERT INTO conversation_memory (org_id, session_id, user_id, messages) VALUES ($1, $2, $3, '[]')`, org, session, leaver)
	e.execOrg(t, org, `INSERT INTO memory_records (org_id, layer, key, value, status, scope, owner_id)
		VALUES ($1, 'working', 'private-note', '{}', 'observed', 'private', $2)`, org, leaver)

	t.Run("the preview says what will happen and blocks nothing", func(t *testing.T) {
		p, err := e.svc.PreviewAccountDeletion(ctx, actorFor(org, leaver))
		if err != nil {
			t.Fatal(err)
		}
		if p.Email != "leaver@example.com" {
			t.Errorf("preview email = %q", p.Email)
		}
		if p.PrivateItems != 2 {
			t.Errorf("preview private items = %d, want 2 — the one private note in Acme and the one left in the workspace they departed", p.PrivateItems)
		}
		if len(p.Blockers) != 0 {
			t.Errorf("preview blocks a deletion that should be allowed: %v", p.Blockers)
		}
		if len(p.Workspaces) != 1 || p.Workspaces[0] != "Acme" {
			t.Errorf("preview workspaces = %v, want just the one they are still in", p.Workspaces)
		}
	})

	t.Run("a typed address that does not match changes nothing", func(t *testing.T) {
		_, err := e.svc.DeleteAccount(ctx, actorFor(org, leaver), "someone@else.example", "")
		if err == nil {
			t.Fatal("a deletion went through on a mismatched address")
		}
		if n := e.count(t, "documents", org); n != 2 {
			t.Errorf("documents = %d after a refused deletion, want both untouched", n)
		}
	})

	receipt, err := e.svc.DeleteAccount(ctx, actorFor(org, leaver), "  LEAVER@example.com ", "")
	if err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}

	t.Run("the private item and what was derived from it are gone", func(t *testing.T) {
		if n := e.count(t, "documents", org); n != 1 {
			t.Errorf("documents = %d, want only the team's", n)
		}
		var title string
		if err := e.pool.QueryRow(postgres.WithOrgID(ctx, org), `SELECT title FROM documents WHERE id = $1`, sharedDoc).Scan(&title); err != nil {
			t.Fatalf("the workspace's own document went with the account: %v", err)
		}
		var evidence int
		if err := e.pool.QueryRow(postgres.WithOrgID(ctx, org), `SELECT count(*) FROM evidence WHERE doc_id = $1`, privDoc).Scan(&evidence); err != nil {
			t.Fatal(err)
		}
		if evidence != 0 {
			t.Error("evidence derived from the private item survived it")
		}
		if receipt.RowsDeleted["documents (private)"] != 2 {
			t.Errorf("receipt says %d private documents, want 2 (one in Acme, one in the workspace they left)",
				receipt.RowsDeleted["documents (private)"])
		}
	})

	t.Run("workspace items stay, attributed to nobody", func(t *testing.T) {
		var createdBy *uuid.UUID
		if err := e.pool.QueryRow(postgres.WithOrgID(ctx, org),
			`SELECT created_by FROM documents WHERE id = $1`, sharedDoc).Scan(&createdBy); err != nil {
			t.Fatal(err)
		}
		if createdBy != nil {
			t.Errorf("created_by = %v, want NULL so the item reads as a former member's", createdBy)
		}
	})

	t.Run("memberships end rather than disappear", func(t *testing.T) {
		var live, ended int
		if err := e.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE m.deleted_at IS NULL), count(*) FROM organization_members m
			JOIN organizations o ON o.id = m.org_id WHERE m.user_id = $1 AND o.deleted_at IS NULL`, leaver).Scan(&live, &ended); err != nil {
			t.Fatal(err)
		}
		if live != 0 {
			t.Errorf("%d memberships are still live", live)
		}
		if ended != 2 {
			t.Errorf("membership rows = %d, want the 2 records of where they were kept as ended", ended)
		}
	})

	t.Run("every way back in is closed", func(t *testing.T) {
		var sessions, devices, tokens int
		if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM sessions WHERE user_id = $1`, leaver).Scan(&sessions); err != nil {
			t.Fatal(err)
		}
		if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM device_tokens WHERE user_id = $1`, leaver).Scan(&devices); err != nil {
			t.Fatal(err)
		}
		if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM mcp_access_tokens WHERE user_id = $1`, leaver).Scan(&tokens); err != nil {
			t.Fatal(err)
		}
		if sessions+devices+tokens != 0 {
			t.Errorf("credentials left alive: sessions=%d device_tokens=%d mcp_tokens=%d", sessions, devices, tokens)
		}
	})

	t.Run("the account is anonymised, not deleted", func(t *testing.T) {
		var email, name, status string
		if err := e.pool.QueryRow(ctx, `SELECT email, name, status FROM users WHERE id = $1`, leaver).Scan(&email, &name, &status); err != nil {
			t.Fatalf("the user row went, but audit rows still reference it: %v", err)
		}
		if email == "leaver@example.com" || name == "Leaver" || status != "erased" {
			t.Errorf("account not anonymised: email=%q name=%q status=%q", email, name, status)
		}
	})

	t.Run("their own memory and history are gone", func(t *testing.T) {
		for _, q := range []string{
			`SELECT count(*) FROM conversation_memory WHERE user_id = $1`,
			`SELECT count(*) FROM memory_records WHERE owner_id = $1`,
		} {
			var n int
			if err := e.pool.QueryRow(postgres.WithOrgID(ctx, org), q, leaver).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n != 0 {
				t.Errorf("%s: %d rows name the account", q, n)
			}
		}
	})

	t.Run("the receipt is written and emailed", func(t *testing.T) {
		stored := e.receiptFor(t, "account", leaver)
		if stored == nil {
			t.Fatal("no deletion receipt was written")
		}
		if e.mailer.sent != 1 || e.mailer.to != "leaver@example.com" {
			t.Errorf("receipt emails = %d to %q, want 1 to the account's address", e.mailer.sent, e.mailer.to)
		}
		if len(e.mailer.lines) == 0 {
			t.Error("the receipt email had nothing in it")
		}
		if len(receipt.Leftovers) != 0 {
			t.Errorf("a clean deletion reported leftovers: %v", receipt.Leftovers)
		}
	})
}

// TestAccountFilesGoWithIt: the account's export archives and import spools are
// deleted from storage, and a file the store will not delete is reported rather
// than assumed gone.
func TestAccountFilesGoWithIt(t *testing.T) {
	e := newAccountEnv(t)
	ctx := context.Background()
	org := e.seedOrg(t, "Files")
	leaver := e.seedUser(t, "exporter@example.com")
	owner := e.seedUser(t, "boss@example.com")
	e.exec(t, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, 'member'), ($1, $3, 'owner')`, org, leaver, owner)

	archive := "exports/" + org.String() + "/mine.zip"
	spool := "imports/" + org.String() + "/mine.zip"
	e.writeFile(t, archive)
	e.writeFile(t, spool)
	e.exec(t, `INSERT INTO export_jobs (org_id, requested_by, scope, storage_path) VALUES ($1, $2, 'personal', $3)`, org, leaver, archive)
	e.exec(t, `INSERT INTO import_jobs (org_id, requested_by, storage_path) VALUES ($1, $2, $3)`, org, leaver, spool)

	if _, err := e.svc.DeleteAccount(ctx, actorFor(org, leaver), "exporter@example.com", ""); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	for _, p := range []string{archive, spool} {
		if e.fileExists(t, p) {
			t.Errorf("%s outlived the account that owned it", p)
		}
	}
}

// TestDeleteAccountSoleOwnerIsBlocked: a workspace cannot be left ownerless.
// The person is told which one and what to do, and nothing is erased.
func TestDeleteAccountSoleOwnerIsBlocked(t *testing.T) {
	e := newAccountEnv(t)
	ctx := context.Background()
	org := e.seedOrg(t, "Solo Workspace")
	user := e.seedUser(t, "solo@example.com")
	e.exec(t, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, 'owner')`, org, user)
	e.execOrg(t, org, `INSERT INTO documents (org_id, title, content_hash, status, created_by, visibility)
		VALUES ($1, 'Private', $2, 'uploaded', $3, 'private')`, org, "hash-"+uuid.NewString(), user)

	preview, err := e.svc.PreviewAccountDeletion(ctx, actorFor(org, user))
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Blockers) == 0 || !strings.Contains(strings.Join(preview.Blockers, " "), "Solo Workspace") {
		t.Errorf("preview does not say the workspace would be left ownerless: %v", preview.Blockers)
	}

	_, err = e.svc.DeleteAccount(ctx, actorFor(org, user), "solo@example.com", "")
	if err == nil {
		t.Fatal("the only owner of a workspace deleted their account anyway")
	}
	var httpErr *httpx.Error
	if !errors.As(err, &httpErr) || httpErr.Status != 409 {
		t.Errorf("blocked deletion returned %v, want a 409 the UI can explain", err)
	}
	if n := e.count(t, "documents", org); n != 1 {
		t.Error("a blocked deletion erased something anyway")
	}
}

// TestDeleteAccountUnderLegalHoldIsBlocked: never destroy what a hold protects.
func TestDeleteAccountUnderLegalHoldIsBlocked(t *testing.T) {
	e := newAccountEnv(t)
	ctx := context.Background()
	org := e.seedOrg(t, "Under Hold")
	user := e.seedUser(t, "held@example.com")
	other := e.seedUser(t, "owner@example.com")
	e.exec(t, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, 'member'), ($1, $3, 'owner')`, org, user, other)
	e.exec(t, `UPDATE organizations SET legal_hold = TRUE WHERE id = $1`, org)

	preview, err := e.svc.PreviewAccountDeletion(ctx, actorFor(org, user))
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Blockers) == 0 {
		t.Error("the preview does not mention the legal hold it will stop on")
	}
	if _, err := e.svc.DeleteAccount(ctx, actorFor(org, user), "held@example.com", ""); err == nil {
		t.Fatal("account deletion went through inside a legal hold")
	}
	var email, status string
	if err := e.pool.QueryRow(ctx, `SELECT email, status FROM users WHERE id = $1`, user).Scan(&email, &status); err != nil {
		t.Fatal(err)
	}
	if email != "held@example.com" {
		t.Error("a blocked deletion anonymised the account anyway")
	}
}

// TestDeleteAccountNeedsASecondFactor: when the account has one, the deletion
// is not complete without it — the typed address alone is not enough.
func TestDeleteAccountNeedsASecondFactor(t *testing.T) {
	e := newAccountEnv(t)
	ctx := context.Background()
	org := e.seedOrg(t, "MFA Workspace")
	user := e.seedUser(t, "mfa@example.com")
	other := e.seedUser(t, "owner@example.com")
	e.exec(t, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, 'member'), ($1, $3, 'owner')`, org, user, other)
	e.exec(t, `UPDATE users SET mfa_enabled_at = NOW() WHERE id = $1`, user)

	preview, err := e.svc.PreviewAccountDeletion(ctx, actorFor(org, user))
	if err != nil {
		t.Fatal(err)
	}
	if !preview.MFARequired {
		t.Error("the preview does not ask for a second factor the account has")
	}
	for _, code := range []string{"", "000000"} {
		_, err := e.svc.DeleteAccount(ctx, actorFor(org, user), "mfa@example.com", code)
		if err == nil {
			t.Fatalf("deletion went through with code %q", code)
		}
		if !strings.Contains(err.Error(), "code") {
			t.Errorf("code %q: error = %v, want one about the code", code, err)
		}
	}
	var status string
	if err := e.pool.QueryRow(ctx, `SELECT status FROM users WHERE id = $1`, user).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status == "erased" {
		t.Error("an account was erased without its second factor")
	}
}

// TestDeleteAccountRefusesWhenNotConfigured: without the item purger or the
// eraser, a deletion would silently leave private items behind. Refusing is the
// only honest answer.
func TestDeleteAccountRefusesWhenNotConfigured(t *testing.T) {
	e := newTestEnv(t)
	org := e.seedOrg(t, "Unconfigured")
	user := e.seedUser(t, "unconfigured@example.com")
	if _, err := e.svc.DeleteAccount(context.Background(), actorFor(org, user), "unconfigured@example.com", ""); err == nil {
		t.Fatal("account deletion ran without the collaborators that make it complete")
	}
}

// TestAccountDeletionIsPerWorkspace is the RLS half of the story: forced
// row-level security means a single unscoped DELETE would silently touch
// nothing, so the sweep has to run once per membership — including the
// workspaces the person already left.
func TestAccountDeletionIsPerWorkspace(t *testing.T) {
	e := newAccountEnv(t)
	ctx := context.Background()
	left := e.seedOrg(t, "Left Behind")
	user := e.seedUser(t, "departed@example.com")
	owner := e.seedUser(t, "stillthere@example.com")
	e.exec(t, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, 'member'), ($1, $3, 'owner')`, left, user, owner)
	e.exec(t, `INSERT INTO mcp_access_tokens (org_id, user_id, name, token_hash) VALUES ($1, $2, 'Old token', $3)`,
		left, user, "tok-"+uuid.NewString())
	e.exec(t, `UPDATE organization_members SET deleted_at = NOW() WHERE org_id = $1 AND user_id = $2`, left, user)

	if _, err := e.svc.DeleteAccount(ctx, actorFor(left, user), "departed@example.com", ""); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	var tokens int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM mcp_access_tokens WHERE org_id = $1`, left).Scan(&tokens); err != nil {
		t.Fatal(err)
	}
	if tokens != 0 {
		t.Errorf("%d tokens still name the account in a workspace they had left — the sweep skipped a tenant", tokens)
	}
}
