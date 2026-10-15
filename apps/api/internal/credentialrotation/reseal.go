// Package credentialrotation brings stored credentials forward onto the
// current encryption key.
//
// A key that cannot be rotated is a key that never changes: re-keying a
// single-key cipher makes every stored credential unreadable, so in practice
// the original key stays in the secret manifest, the deploy logs and the
// laptop that generated it, for the life of the product. security.Cipher holds
// a keyring so a new key can be introduced without a flag day; this package is
// the other half — the walk over the stored values that moves them from the
// key that sealed them to the key that is current, so the old one can finally
// be dropped.
//
// The registry below is the whole list of encrypted columns. It is exhaustive
// by construction: `TestEveryByteaColumnIsRegistered` enumerates the catalog
// and fails if a bytea column exists that is not here, so a new encrypted
// column cannot be added without the rotation deciding what to do with it —
// the failure mode that matters, because an unregistered column is one that
// silently keeps working until the day the old key is removed, and then does
// not.
package credentialrotation

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sort"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/security"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ConnectorEnvelope is the prefix on connector_credentials.encrypted_payload.
// It is defined here, next to the walk that has to strip it, and
// connector/infrastructure asserts its own sealCredential writes the same
// bytes — the two are the same fact and a test keeps them from drifting.
var ConnectorEnvelope = []byte("enc:v1:")

// Column names one column whose values are sealed with the credential cipher.
type Column struct {
	Table string
	Name  string

	// ID is the primary key the walk pages by and updates on, when it is not
	// `id` (connector_credentials is keyed by connector_id). It has to be
	// unique and never NULL.
	ID string

	// Envelope is a prefix written ahead of the sealed bytes, or nil when the
	// column holds the cipher blob alone. A value without the envelope on an
	// enveloped column is a row written before encryption existed: it is
	// plaintext, and the walk seals it rather than skipping it.
	Envelope []byte

	// Global marks a column whose table has no tenant column, so it is walked
	// once with no org in the context instead of once per workspace.
	Global bool
}

// Columns is every column in the schema that holds an encrypted credential.
var Columns = []Column{
	{Table: "provider_settings", Name: "api_key_encrypted"},
	{Table: "ai_accounts", Name: "api_key_enc"},
	{Table: "business_brains", Name: "api_key_enc"},
	{Table: "connector_credentials", Name: "encrypted_payload", ID: "connector_id", Envelope: ConnectorEnvelope},
	// Two-factor secrets hang off the user, not the workspace: a person's
	// second factor is theirs across every workspace they belong to.
	{Table: "users", Name: "mfa_secret_enc", Global: true},
	{Table: "users", Name: "mfa_pending_secret_enc", Global: true},
	// The internal admin portal's second factors (ADR-020). Platform administrators
	// are not workspace members, so these too are walked once, globally.
	{Table: "platform_admins", Name: "mfa_secret_enc", Global: true},
	{Table: "platform_admins", Name: "mfa_pending_enc", Global: true},
}

// batch is how many rows are read per round trip. Small enough that a
// mis-estimated table does not hold a large result set in memory, large enough
// that the walk is not one query per credential.
const batch = 500

// Result is what a walk found and did, per "table.column".
type Result struct {
	Scanned  map[string]int
	Resealed map[string]int
	// Sealed counts rows that held plaintext and now hold ciphertext (a
	// pre-encryption connector credential).
	Sealed map[string]int
	Failed map[string]int

	// failures keeps the first few errors themselves — the row id and the
	// reason, never the value — because "17 values could not be read" without
	// one example is not something an operator can act on.
	failures []error
}

// Failures names the values that could not be read, capped so a database full
// of them does not produce a report nobody reads. FailedTotal is the count.
func (r *Result) Failures() []error { return r.failures }

func newResult() *Result {
	return &Result{
		Scanned:  map[string]int{},
		Resealed: map[string]int{},
		Sealed:   map[string]int{},
		Failed:   map[string]int{},
	}
}

// ResealedTotal is the number of values moved onto the current key.
func (r *Result) ResealedTotal() int {
	n := 0
	for _, v := range r.Resealed {
		n += v
	}
	return n
}

// FailedTotal is the number of values that could not be read — values still
// sealed under a key the process does not hold, or, on an enveloped column,
// something that is neither the envelope nor a cipher blob. Nonzero means the
// old key must not be removed yet.
func (r *Result) FailedTotal() int {
	n := 0
	for _, v := range r.Failed {
		n += v
	}
	return n
}

// Summary is a human-readable line per column, for the job's log.
func (r *Result) Summary() []string {
	keys := map[string]bool{}
	for _, m := range []map[string]int{r.Scanned, r.Resealed, r.Sealed, r.Failed} {
		for k := range m {
			keys[k] = true
		}
	}
	out := make([]string, 0, len(keys))
	for k := range keys {
		out = append(out, fmt.Sprintf("%s: scanned=%d resealed=%d sealed=%d failed=%d",
			k, r.Scanned[k], r.Resealed[k], r.Sealed[k], r.Failed[k]))
	}
	sort.Strings(out)
	return out
}

// Reseal walks every registered column and re-seals each value under the
// cipher's current key. It is idempotent: a second run over an already-migrated
// database rewrites nothing.
//
// dryRun reports what it would do without writing, so an operator can size a
// rotation before running it — and, more to the point, can see the failure
// count while the old key is still there to fix it.
func Reseal(ctx context.Context, pool *pgxpool.Pool, cipher *security.Cipher, dryRun bool) (*Result, error) {
	if pool == nil {
		return nil, errors.New("credential rotation needs a database pool")
	}
	if cipher == nil {
		return nil, errors.New("credential rotation needs the encryption key")
	}
	res := newResult()

	// The tenant-scoped columns are walked once per workspace, because the
	// policies compare app.current_org with the row's org_id: a walk without an
	// org would see no rows at all. organizations is the one table with no
	// tenant column to scope by, which is what makes it the enumeration.
	orgs, err := organizationIDs(ctx, pool)
	if err != nil {
		return res, err
	}
	for _, org := range orgs {
		orgCtx := postgres.WithOrgID(ctx, org)
		for _, col := range Columns {
			if col.Global {
				continue
			}
			if err := walk(orgCtx, pool, cipher, col, dryRun, res); err != nil {
				return res, fmt.Errorf("workspace %s: %w", org, err)
			}
		}
	}
	for _, col := range Columns {
		if !col.Global {
			continue
		}
		if err := walk(ctx, pool, cipher, col, dryRun, res); err != nil {
			return res, err
		}
	}
	return res, nil
}

func organizationIDs(ctx context.Context, pool *pgxpool.Pool) ([]uuid.UUID, error) {
	rows, err := pool.Query(ctx, `SELECT id FROM organizations ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list workspaces: %w", err)
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// walk reads one column in id order, re-sealing each value that needs it.
//
// The read is keyset-paginated rather than a single SELECT: credentials are few
// per workspace, but "few" is an assumption about other people's data, and a
// job that dies on a large tenant is worse than one that takes another minute.
// It also means a failed row is reported and stepped over, rather than
// aborting the whole rotation — the operator needs the complete list of values
// they still need the old key for.
func walk(ctx context.Context, pool *pgxpool.Pool, cipher *security.Cipher, col Column, dryRun bool, res *Result) error {
	key := col.Table + "." + col.Name
	id := col.idColumn()
	// Identifiers come from the registry above, never from input, but they are
	// still quoted rather than interpolated raw.
	sel := fmt.Sprintf(`SELECT %s, %s FROM %s WHERE %s IS NOT NULL AND %s > $1 ORDER BY %s LIMIT $2`,
		quoteIdent(id), quoteIdent(col.Name), quoteIdent(col.Table), quoteIdent(col.Name), quoteIdent(id), quoteIdent(id))
	upd := fmt.Sprintf(`UPDATE %s SET %s = $2 WHERE %s = $1`, quoteIdent(col.Table), quoteIdent(col.Name), quoteIdent(id))

	last := uuid.Nil
	for {
		page, err := readPage(ctx, pool, sel, last)
		if err != nil {
			return fmt.Errorf("read %s: %w", key, err)
		}
		if len(page) == 0 {
			return nil
		}
		for _, r := range page {
			res.Scanned[key]++
			out, changed, sealed, err := rewrap(cipher, col, r.val)
			if err != nil {
				res.Failed[key]++
				if res.FailedTotal() <= 20 {
					// The id, not the value: a log line is not a place to put
					// ciphertext, and the id is what an operator needs.
					res.failures = append(res.failures, fmt.Errorf("%s id=%s: %w", key, r.id, err))
				}
				continue
			}
			if !changed {
				continue
			}
			res.Resealed[key]++
			if sealed {
				res.Sealed[key]++
			}
			if dryRun {
				continue
			}
			if _, err := pool.Exec(ctx, upd, r.id, out); err != nil {
				return fmt.Errorf("write %s id=%s: %w", key, r.id, err)
			}
		}
		last = page[len(page)-1].id
		if len(page) < batch {
			return nil
		}
	}
}

// rewrap returns the value to store for a stored value, whether it differs
// from what is there, and whether it was plaintext that this pass encrypted.
func rewrap(cipher *security.Cipher, col Column, stored []byte) ([]byte, bool, bool, error) {
	body := stored
	if len(col.Envelope) > 0 {
		if !bytes.HasPrefix(stored, col.Envelope) {
			// Written before this column was encrypted. Sealing it is the
			// point of the walk on an enveloped column, and it is why the
			// envelope exists: it is what makes the two distinguishable.
			out, err := cipher.Encrypt(stored)
			if err != nil {
				return nil, false, false, err
			}
			return append(append([]byte{}, col.Envelope...), out...), true, true, nil
		}
		body = stored[len(col.Envelope):]
	}
	out, changed, err := cipher.Reseal(body)
	if err != nil {
		return nil, false, false, err
	}
	if !changed {
		return stored, false, false, nil
	}
	if len(col.Envelope) == 0 {
		return out, true, false, nil
	}
	return append(append([]byte{}, col.Envelope...), out...), true, false, nil
}

// pageRow is one value to look at, with the key that identifies it.
type pageRow struct {
	id  uuid.UUID
	val []byte
}

func readPage(ctx context.Context, pool *pgxpool.Pool, sel string, after uuid.UUID) ([]pageRow, error) {
	rows, err := pool.Query(ctx, sel, after, batch)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []pageRow
	for rows.Next() {
		var r pageRow
		if err := rows.Scan(&r.id, &r.val); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// idColumn is the primary key the walk pages by, defaulted the way nearly
// every table in this schema spells it.
func (c Column) idColumn() string {
	if c.ID != "" {
		return c.ID
	}
	return "id"
}

func quoteIdent(s string) string {
	return `"` + s + `"`
}
