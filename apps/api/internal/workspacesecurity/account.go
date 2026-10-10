package workspacesecurity

// Account deletion (DELETE /me), self-service.
//
// A person can leave and take their private things with them. What the
// workspace owns stays: items shared with the workspace remain, attributed to
// nobody, because a workspace's knowledge is not one person's to delete. The
// account row survives too — anonymised, so the audit trail and every foreign
// key that points at it keep working — and the receipt says exactly what went.
//
// Two things decide what happens to a row that names the person, and both are
// already written down: the schema's own ON DELETE rule on its foreign key
// (CASCADE means the row was theirs, SET NULL means only the attribution was),
// and a short list of exceptions where the workspace's record outlives the
// person. The list is read from the catalog at deletion time, not maintained
// here, and TestAccountSweepCoversEveryUserReference fails when a new table
// pointing at users is neither CASCADE, SET NULL, nor an exception — so the
// sweep cannot fall behind the schema.

import (
	"context"
	"fmt"
	"strings"

	"company-brain/api/internal/governance/actionpolicy"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/shared/httpx"

	"github.com/google/uuid"
)

// AccountEraser anonymises an account (compliance.Service.EraseAccount).
type AccountEraser interface {
	EraseAccount(ctx context.Context, userID uuid.UUID) error
}

// PrivateItemPurger hard-deletes a person's private items in one workspace and
// everything derived from them (lifecycle.Service.PurgePrivateItems).
type PrivateItemPurger interface {
	PurgePrivateItems(ctx context.Context, orgID, userID string) (int, error)
}

// AccountDeps are the collaborators account deletion needs. Both are required:
// without the item purger a deletion would silently leave private items behind,
// and that is worse than refusing.
type AccountDeps struct {
	Items PrivateItemPurger
	Erase AccountEraser
}

// SetAccountDeps wires self-service account deletion.
func (s *Service) SetAccountDeps(d AccountDeps) { s.account = d }

// userRefException: columns that reference a user but must not be swept the way
// their foreign key says. Memberships are ended rather than deleted, because a
// workspace keeps the record of who was in it.
const userRefException = "organization_members.user_id"

// AccountDeletionPreview is what deleting the account would do, so the person
// can see it before typing their address — and so a blocked deletion says why
// rather than failing at the last step.
type AccountDeletionPreview struct {
	Email        string   `json:"email"`
	Workspaces   []string `json:"workspaces"`
	PrivateItems int      `json:"private_items"`
	MFARequired  bool     `json:"mfa_required"`
	Blockers     []string `json:"blockers"`
}

type membership struct {
	orgID     uuid.UUID
	name      string
	role      string
	ended     bool
	legalHold bool
}

// memberships lists every workspace the person is or was part of. The ones
// they already left matter: their rows still name them, and the tenant GUC —
// the only key into another workspace's rows under RLS — is set from this list.
func (s *Service) memberships(ctx context.Context, userID uuid.UUID) ([]membership, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT o.id, o.name, m.role, m.deleted_at IS NOT NULL, o.legal_hold
		FROM organization_members m
		JOIN organizations o ON o.id = m.org_id
		WHERE m.user_id = $1 AND o.deleted_at IS NULL
		ORDER BY o.name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []membership
	for rows.Next() {
		var m membership
		if err := rows.Scan(&m.orgID, &m.name, &m.role, &m.ended, &m.legalHold); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// soleOwnerships lists the workspaces where this person is the only owner.
// A workspace cannot be left ownerless: the deletion stops here until they
// hand it over or schedule the workspace's own deletion.
func (s *Service) soleOwnerships(ctx context.Context, userID uuid.UUID, ms []membership) ([]string, error) {
	var out []string
	for _, m := range ms {
		if m.ended || m.role != actionpolicy.RoleOwner {
			continue
		}
		var others bool
		if err := s.pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM organization_members
				WHERE org_id = $1 AND user_id <> $2 AND role = $3 AND deleted_at IS NULL)`,
			m.orgID, userID, actionpolicy.RoleOwner).Scan(&others); err != nil {
			return nil, err
		}
		if !others {
			out = append(out, m.name)
		}
	}
	return out, nil
}

// PreviewAccountDeletion answers what would happen, including the two things
// that stop it: a legal hold on any workspace they belong to, and sole
// ownership of one.
func (s *Service) PreviewAccountDeletion(ctx context.Context, a httpx.Actor) (*AccountDeletionPreview, error) {
	out := &AccountDeletionPreview{Workspaces: []string{}, Blockers: []string{}}
	if err := s.pool.QueryRow(ctx,
		`SELECT email, mfa_enabled_at IS NOT NULL FROM users WHERE id = $1`, a.UserID).
		Scan(&out.Email, &out.MFARequired); err != nil {
		return nil, err
	}
	ms, err := s.memberships(ctx, a.UserID)
	if err != nil {
		return nil, err
	}
	var held []string
	for _, m := range ms {
		if m.ended {
			continue
		}
		out.Workspaces = append(out.Workspaces, m.name)
		if m.legalHold {
			held = append(held, m.name)
		}
	}
	if len(held) > 0 {
		out.Blockers = append(out.Blockers, fmt.Sprintf(
			"%s is under legal hold — an owner or admin there has to lift it first", strings.Join(held, ", ")))
	}
	sole, err := s.soleOwnerships(ctx, a.UserID, ms)
	if err != nil {
		return nil, err
	}
	if len(sole) > 0 {
		out.Blockers = append(out.Blockers, fmt.Sprintf(
			"you are the only owner of %s — transfer ownership or delete the workspace first", strings.Join(sole, ", ")))
	}
	items, err := s.countPrivateItems(ctx, a.UserID, ms)
	if err != nil {
		return nil, err
	}
	out.PrivateItems = items
	return out, nil
}

// countPrivateItems counts what a deletion would take with it, across every
// workspace the person's rows still name — including the ones they have left.
// The org is named in the statement rather than left to row-level security:
// the count has to be the same number whether or not the connection is subject
// to the policy.
func (s *Service) countPrivateItems(ctx context.Context, userID uuid.UUID, ms []membership) (int, error) {
	total := 0
	for _, m := range ms {
		var n int
		if err := s.pool.QueryRow(postgres.WithOrgID(ctx, m.orgID),
			`SELECT count(*) FROM documents WHERE org_id = $1 AND created_by = $2 AND visibility = 'private'`,
			m.orgID, userID).Scan(&n); err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

// DeleteAccount erases the caller's account after typed-email confirmation
// (and a second factor, when they have one). It returns the receipt it wrote.
func (s *Service) DeleteAccount(ctx context.Context, a httpx.Actor, confirm, code string) (*Receipt, error) {
	if s.account.Items == nil || s.account.Erase == nil {
		return nil, httpx.Unavailable("account deletion is not configured on this server")
	}

	// Everything up to the first write is a check, so a refused deletion
	// changes nothing at all.
	var (
		email      string
		mfaEnabled bool
	)
	if err := s.pool.QueryRow(ctx,
		`SELECT email, mfa_enabled_at IS NOT NULL FROM users WHERE id = $1`, a.UserID).
		Scan(&email, &mfaEnabled); err != nil {
		return nil, err
	}
	if !strings.EqualFold(strings.TrimSpace(confirm), email) {
		return nil, httpx.Invalid("type your email address exactly to confirm")
	}
	if mfaEnabled {
		if strings.TrimSpace(code) == "" {
			return nil, httpx.Invalid("enter a code from your authenticator app to finish")
		}
		ok, err := s.CheckCode(ctx, a.UserID, code)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, httpx.Invalid("that code didn't match")
		}
	}

	ms, err := s.memberships(ctx, a.UserID)
	if err != nil {
		return nil, err
	}
	for _, m := range ms {
		if m.legalHold && !m.ended {
			return nil, httpx.Conflict("%s is under legal hold, so nothing in it can be erased yet", m.name)
		}
	}
	sole, err := s.soleOwnerships(ctx, a.UserID, ms)
	if err != nil {
		return nil, err
	}
	if len(sole) > 0 {
		return nil, httpx.Conflict("you are the only owner of %s — transfer ownership or delete the workspace first", strings.Join(sole, ", "))
	}

	receipt := Receipt{
		SubjectType:  "account",
		SubjectID:    a.UserID,
		SubjectLabel: "Account",
		DeletedAt:    s.now().UTC(),
		RowsDeleted:  map[string]int64{},
		Leftovers:    []string{},
	}

	// 1. Private items, workspace by workspace. This is the Phase 4 purge, the
	//    same one the trash and the retention sweep use, so an item erased
	//    here leaves exactly what an item erased there leaves: no orphaned
	//    chunks, embeddings, memory or graph nodes.
	for _, m := range ms {
		n, err := s.account.Items.PurgePrivateItems(postgres.WithOrgID(ctx, m.orgID), m.orgID.String(), a.UserID.String())
		if err != nil {
			s.log.Error("account deletion: private items", "org", m.orgID, "user", a.UserID, "error", err)
			receipt.Leftovers = append(receipt.Leftovers, fmt.Sprintf("private items in %s could not all be erased", m.name))
			continue
		}
		receipt.RowsDeleted["documents (private)"] += int64(n)
	}

	// 2. Stored files the account owns directly: its export archives and
	//    import spools. The rows go in the sweep below; the objects only this
	//    listing can reach.
	files, fileLeftovers := s.deleteUserFiles(ctx, a.UserID, ms)
	receipt.FilesDeleted = files
	receipt.Leftovers = append(receipt.Leftovers, fileLeftovers...)

	// 3. Everything that references the person, by the schema's own rule.
	if err := s.sweepUserReferences(ctx, a.UserID, ms, receipt.RowsDeleted, &receipt.Leftovers); err != nil {
		return nil, err
	}

	// 4. Their own memory and history — rows that name them but carry no
	//    foreign key, so no rule would have found them.
	if err := s.erasePersonalRows(ctx, a.UserID, ms, receipt.RowsDeleted); err != nil {
		return nil, err
	}

	// 5. The workspaces stop counting them as a member. The rows stay, ended:
	//    a workspace keeps the record of who was in it.
	tag, err := s.pool.Exec(ctx,
		`UPDATE organization_members SET deleted_at = NOW() WHERE user_id = $1 AND deleted_at IS NULL`, a.UserID)
	if err != nil {
		return nil, err
	}
	if n := tag.RowsAffected(); n > 0 {
		receipt.RowsDeleted["organization_members (ended)"] = n
	}

	// 6. The account itself: anonymised, not deleted, so audit and history keep
	//    their foreign keys. This also kills every session and every token, so
	//    the caller is signed out by their own request.
	if err := s.account.Erase.EraseAccount(ctx, a.UserID); err != nil {
		return nil, err
	}

	if err := s.writeReceipt(ctx, receipt); err != nil {
		s.log.Error("account deletion: could not write the receipt", "user", a.UserID, "error", err)
	}
	s.sendReceipt(ctx, email, "Your Breno account was erased", receipt)
	s.log.Info("account deletion: account erased", "user", a.UserID,
		"rows", receipt.TotalRows(), "files", files, "leftovers", len(receipt.Leftovers))
	return &receipt, nil
}

// userReference is one column that points at users, with the schema's own
// answer to what should happen to its rows when the person goes.
type userReference struct {
	Table      string
	Column     string
	DeleteRule string
	OrgScoped  bool
}

// The query reads pg_catalog rather than information_schema, and that is not a
// style preference.
//
// information_schema.constraint_column_usage ends with `WHERE
// pg_has_role(tblowner, 'USAGE')`, where the owner is the owner of the table
// the foreign key points AT. The API connects as brainers_app, which owns
// nothing — every table belongs to whoever ran the migrations — so the view
// returns no rows at all for it, and this sweep would find no references to
// erase and report a clean deletion having erased nothing. (Verified against a
// non-superuser role: 744 rows for the owner, 0 for the application role.)
// pg_catalog is not privilege-filtered, and the constraint metadata in it is
// the same schema this repository's migrations define.
func (s *Service) userReferences(ctx context.Context) ([]userReference, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT t.relname, a.attname,
		       CASE c.confdeltype
		           WHEN 'c' THEN 'CASCADE'
		           WHEN 'n' THEN 'SET NULL'
		           WHEN 'd' THEN 'SET DEFAULT'
		           WHEN 'r' THEN 'RESTRICT'
		           ELSE 'NO ACTION'
		       END,
		       EXISTS (SELECT 1 FROM pg_attribute oc
		               WHERE oc.attrelid = c.conrelid AND oc.attname = 'org_id'
		                 AND NOT oc.attisdropped)
		FROM pg_constraint c
		JOIN pg_class t ON t.oid = c.conrelid
		JOIN pg_class rt ON rt.oid = c.confrelid
		JOIN pg_namespace n ON n.oid = t.relnamespace
		JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = ANY (c.conkey)
		WHERE c.contype = 'f'
		  AND n.nspname = current_schema()
		  AND t.relkind = 'r'
		  AND rt.relnamespace = t.relnamespace
		  AND rt.relname = 'users'
		  AND NOT a.attisdropped
		ORDER BY t.relname, a.attname`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []userReference
	for rows.Next() {
		var r userReference
		if err := rows.Scan(&r.Table, &r.Column, &r.DeleteRule, &r.OrgScoped); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// sweepUserReferences applies each foreign key's own rule. CASCADE means the
// row was the person's, so it goes; SET NULL means only the attribution was,
// so it is cleared and the workspace item survives with no owner. Anything
// else is reported rather than guessed at.
//
// Tables that carry an org_id are swept once per workspace the person was ever
// part of — under row-level security the tenant GUC decides which rows a
// statement can even see, and a workspace they left still has rows naming them.
func (s *Service) sweepUserReferences(ctx context.Context, userID uuid.UUID, ms []membership, counts map[string]int64, leftovers *[]string) error {
	refs, err := s.userReferences(ctx)
	if err != nil {
		return err
	}
	orgCtxs := make([]context.Context, 0, len(ms))
	for _, m := range ms {
		orgCtxs = append(orgCtxs, postgres.WithOrgID(ctx, m.orgID))
	}
	for _, r := range refs {
		key := r.Table + "." + r.Column
		if key == userRefException {
			continue // ended in step 5, not swept
		}
		var sql string
		switch r.DeleteRule {
		case "CASCADE":
			sql = fmt.Sprintf("DELETE FROM %s WHERE %s = $1", quoteIdent(r.Table), quoteIdent(r.Column))
		case "SET NULL":
			sql = fmt.Sprintf("UPDATE %s SET %s = NULL WHERE %s = $1",
				quoteIdent(r.Table), quoteIdent(r.Column), quoteIdent(r.Column))
		default:
			*leftovers = append(*leftovers, fmt.Sprintf("%s: rows still name this account", key))
			continue
		}
		if !r.OrgScoped {
			tag, err := s.pool.Exec(ctx, sql, userID)
			if err != nil {
				return fmt.Errorf("account deletion: %s: %w", key, err)
			}
			if n := tag.RowsAffected(); n > 0 {
				counts[r.Table] += n
			}
			continue
		}
		for _, octx := range orgCtxs {
			tag, err := s.pool.Exec(octx, sql, userID)
			if err != nil {
				return fmt.Errorf("account deletion: %s: %w", key, err)
			}
			if n := tag.RowsAffected(); n > 0 {
				counts[r.Table] += n
			}
		}
	}
	return nil
}

// erasePersonalRows clears the tables that name the person without a foreign
// key to users — a schema cannot declare a rule for a reference it does not
// have, so these are named here. Each is unambiguously the person's own:
// their side of a conversation, what they searched for, and the memory marked
// private to them.
var personalRows = []string{
	`DELETE FROM conversation_memory WHERE user_id = $1`,
	`DELETE FROM search_history WHERE user_id = $1`,
	`DELETE FROM memory_records WHERE owner_id = $1 AND scope = 'private'`,
}

func (s *Service) erasePersonalRows(ctx context.Context, userID uuid.UUID, ms []membership, counts map[string]int64) error {
	for _, sql := range personalRows {
		// The per-workspace pass covers the RLS-protected tables; the plain
		// context covers the rest. Running both is idempotent — the second
		// pass simply finds nothing left.
		for _, c := range append([]context.Context{ctx}, s.orgContexts(ctx, ms)...) {
			tag, err := s.pool.Exec(c, sql, userID)
			if err != nil {
				return fmt.Errorf("account deletion: personal rows: %w", err)
			}
			if n := tag.RowsAffected(); n > 0 {
				counts[personalTable(sql)] += n
			}
		}
	}
	return nil
}

func (s *Service) orgContexts(ctx context.Context, ms []membership) []context.Context {
	out := make([]context.Context, 0, len(ms))
	for _, m := range ms {
		out = append(out, postgres.WithOrgID(ctx, m.orgID))
	}
	return out
}

// personalTable pulls the table name out of one of the fixed statements above,
// for the receipt's per-table counts.
func personalTable(sql string) string {
	fields := strings.Fields(sql)
	if len(fields) >= 3 {
		return fields[2]
	}
	return "personal rows"
}

// deleteUserFiles removes the stored objects the account owns directly — its
// export archives and import spools — before the sweep drops the rows that
// name them.
func (s *Service) deleteUserFiles(ctx context.Context, userID uuid.UUID, ms []membership) (int, []string) {
	if s.purge.Files == nil {
		return 0, nil
	}
	paths, err := s.userStoragePaths(ctx, userID)
	if err != nil {
		s.log.Warn("account deletion: could not list stored files", "user", userID, "error", err)
		return 0, []string{"stored files could not all be listed"}
	}
	done := 0
	var failed []string
	for _, p := range paths {
		if err := s.purge.Files.Delete(ctx, p); err != nil {
			s.log.Warn("account deletion: file left behind", "user", userID, "path", p, "error", err)
			failed = append(failed, p)
			continue
		}
		done++
	}
	return done, leftoverFiles(failed)
}

// userStoragePaths finds the paths of objects belonging to the account: any
// table that carries both a stored-object column and a CASCADE reference to
// users, read from the catalog so a new one is not missed.
//
// The CASCADE restriction is the policy, not an optimisation. A SET NULL
// reference means the row outlives the person — a workspace document keeps its
// attribution cleared and stays readable — and its stored original belongs to
// that surviving item, not to the account. Only when the row itself goes does
// the object it points at go with it.
func (s *Service) userStoragePaths(ctx context.Context, userID uuid.UUID) ([]string, error) {
	refs, err := s.userReferences(ctx)
	if err != nil {
		return nil, err
	}
	cols, err := s.storageColumns(ctx)
	if err != nil {
		return nil, err
	}
	type ownerColumn struct{ table, column string }
	var owners []ownerColumn
	for _, r := range refs {
		if r.DeleteRule != "CASCADE" || r.Table+"."+r.Column == userRefException {
			continue
		}
		owners = append(owners, ownerColumn{r.Table, r.Column})
	}
	var parts []string
	for _, c := range cols {
		for _, o := range owners {
			if o.table != c.Name {
				continue
			}
			parts = append(parts, fmt.Sprintf(
				"SELECT %s AS path FROM %s WHERE %s = $1 AND COALESCE(%s, '') <> ''",
				quoteIdent(c.Column), quoteIdent(c.Name), quoteIdent(o.column), quoteIdent(c.Column)))
		}
	}
	if len(parts) == 0 {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, strings.Join(parts, " UNION ALL "), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
