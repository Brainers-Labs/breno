package credentialrotation

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/infrastructure/database/postgres/postgrestest"
	"company-brain/api/internal/security"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The tests walk one column at a time under their own workspace's context
// rather than calling Reseal, which enumerates every workspace in the database:
// `go test ./...` runs packages in parallel against one database, and a
// top-level walk would reach into other suites' fixtures — resealing another
// test's legacy plaintext connector credential under this test's key is a
// failure that would appear in *that* test, in another package, intermittently.

// oldKey sealed these values; newKey is what the deployment has moved to. The
// ring holds both, which is the state a rotation passes through.
func ring(t *testing.T, entries ...security.KeyEntry) *security.Cipher {
	t.Helper()
	c, err := security.NewKeyring(entries)
	if err != nil {
		t.Fatalf("keyring: %v", err)
	}
	return c
}

func seedOrg(t *testing.T, pool *pgxpool.Pool, name string) uuid.UUID {
	t.Helper()
	org := uuid.New()
	if _, err := pool.Exec(context.Background(), `INSERT INTO organizations (id, name) VALUES ($1, $2)`, org, name); err != nil {
		t.Fatalf("seed org: %v", err)
	}
	t.Cleanup(func() {
		// One delete: every tenant table these tests write points at the org
		// with ON DELETE CASCADE (migration 097).
		_, _ = pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, org)
	})
	return org
}

// stored reads one column of one row, under the workspace that owns it —
// provider_settings, ai_accounts, business_brains and connector_credentials are
// all under FORCE row-level security, so the read needs the org in the context
// even to see the row the test just wrote.
func stored(t *testing.T, pool *pgxpool.Pool, org uuid.UUID, table, column string, id uuid.UUID) []byte {
	t.Helper()
	idCol := "id"
	for _, c := range Columns {
		if c.Table == table {
			idCol = c.idColumn()
		}
	}
	var v []byte
	q := `SELECT ` + quoteIdent(column) + ` FROM ` + quoteIdent(table) + ` WHERE ` + quoteIdent(idCol) + ` = $1`
	if err := pool.QueryRow(postgres.WithOrgID(context.Background(), org), q, id).Scan(&v); err != nil {
		t.Fatalf("read %s.%s: %v", table, column, err)
	}
	return v
}

// A rotation: values sealed under the old key come out readable under the new
// one alone — which is the only property that matters, because it is what lets
// the old key be deleted.
func TestResealMovesValuesOntoTheNewKey(t *testing.T) {
	pool := postgrestest.Pool(t)
	ctx := context.Background()
	org := seedOrg(t, pool, "credential rotation")
	oldCipher := ring(t, security.KeyEntry{Version: 1, Key: "the-original-key"})
	rotated := ring(t, security.KeyEntry{Version: 2, Key: "the-new-key"}, security.KeyEntry{Version: 1, Key: "the-original-key"})
	orgCtx := postgres.WithOrgID(ctx, org)

	// One row per registered tenant column, every value sealed the old way.
	providerID, accountID, brainID, connectorID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	mustSeal := func(plain string) []byte {
		enc, err := oldCipher.EncryptString(plain)
		if err != nil {
			t.Fatalf("seal: %v", err)
		}
		return enc
	}
	if _, err := pool.Exec(orgCtx, `INSERT INTO provider_settings (id, org_id, provider_name, model_name, api_key_encrypted)
		VALUES ($1, $2, 'openai', 'gpt-4o-mini', $3)`, providerID, org, mustSeal("provider-key")); err != nil {
		t.Fatalf("seed provider: %v", err)
	}
	if _, err := pool.Exec(orgCtx, `INSERT INTO ai_accounts (id, org_id, provider, label, api_key_enc, position)
		VALUES ($1, $2, 'anthropic', 'Main', $3, 0)`, accountID, org, mustSeal("account-key")); err != nil {
		t.Fatalf("seed account: %v", err)
	}
	if _, err := pool.Exec(orgCtx, `INSERT INTO business_brains (id, org_id, name, base_url, model_id, api_key_enc)
		VALUES ($1, $2, 'Expert', 'https://brain.example', 'm', $3)`, brainID, org, mustSeal("brain-key")); err != nil {
		t.Fatalf("seed brain: %v", err)
	}
	if _, err := pool.Exec(orgCtx, `INSERT INTO connectors (id, org_id, name, provider_name) VALUES ($1, $2, 'Slack', 'slack')`, connectorID, org); err != nil {
		t.Fatalf("seed connector: %v", err)
	}
	// One enveloped value sealed the old way, and one row from before
	// connector credentials were encrypted at all — which the walk is also
	// what fixes.
	sealedPayload := append(append([]byte{}, ConnectorEnvelope...), mustSeal(`{"access_token":"t"}`)...)
	if _, err := pool.Exec(orgCtx, `INSERT INTO connector_credentials (connector_id, org_id, auth_type, encrypted_payload)
		VALUES ($1, $2, 'oauth', $3)`, connectorID, org, sealedPayload); err != nil {
		t.Fatalf("seed sealed credential: %v", err)
	}
	plainConnector := uuid.New()
	if _, err := pool.Exec(orgCtx, `INSERT INTO connectors (id, org_id, name, provider_name) VALUES ($1, $2, 'Linear', 'linear')`, plainConnector, org); err != nil {
		t.Fatalf("seed connector: %v", err)
	}
	if _, err := pool.Exec(orgCtx, `INSERT INTO connector_credentials (connector_id, org_id, auth_type, encrypted_payload)
		VALUES ($1, $2, 'api_key', $3)`, plainConnector, org, []byte(`{"api_key":"plaintext"}`)); err != nil {
		t.Fatalf("seed plaintext credential: %v", err)
	}

	// The walk itself, once per registered column, under this workspace.
	res := newResult()
	for _, col := range Columns {
		runCtx := ctx
		if !col.Global {
			runCtx = orgCtx
		}
		if err := walk(runCtx, pool, rotated, col, false, res); err != nil {
			t.Fatalf("walk %s.%s: %v", col.Table, col.Name, err)
		}
	}
	key := func(table, col string) string { return table + "." + col }
	for _, want := range []struct {
		table, col string
		resealed   int
	}{
		{"provider_settings", "api_key_encrypted", 1},
		{"ai_accounts", "api_key_enc", 1},
		{"business_brains", "api_key_enc", 1},
		// Two rows written by this test: the sealed one moves key, and the
		// plaintext one is brought under the current key for the first time —
		// it counts in both totals, because it too is now sealed with it.
		{"connector_credentials", "encrypted_payload", 2},
	} {
		if got := res.Resealed[key(want.table, want.col)]; got != want.resealed {
			t.Errorf("%s.%s resealed=%d, want %d", want.table, want.col, got, want.resealed)
		}
	}
	if got := res.Sealed[key("connector_credentials", "encrypted_payload")]; got != 1 {
		t.Errorf("the pre-encryption credential should have been sealed, sealed=%d", got)
	}
	if res.FailedTotal() != 0 {
		t.Fatalf("nothing should have failed: %v", res.Failures())
	}

	// The property that matters: the values now open under a ring that holds
	// only the new key, which is the state after the old one is retired.
	onlyNew := ring(t, security.KeyEntry{Version: 2, Key: "the-new-key"})
	open := func(v []byte) string {
		s, err := onlyNew.DecryptString(v)
		if err != nil {
			t.Fatalf("decrypt with the new key alone: %v", err)
		}
		return s
	}
	cases := []struct {
		table, col string
		id         uuid.UUID
		want       string
		enveloped  bool
	}{
		{"provider_settings", "api_key_encrypted", providerID, "provider-key", false},
		{"ai_accounts", "api_key_enc", accountID, "account-key", false},
		{"business_brains", "api_key_enc", brainID, "brain-key", false},
		{"connector_credentials", "encrypted_payload", connectorID, `{"access_token":"t"}`, true},
	}
	for _, c := range cases {
		v := stored(t, pool, org, c.table, c.col, c.id)
		if c.enveloped {
			if !bytes.HasPrefix(v, ConnectorEnvelope) {
				t.Fatalf("%s.%s lost its envelope: %q", c.table, c.col, v)
			}
			v = v[len(ConnectorEnvelope):]
		}
		if got := open(v); got != c.want {
			t.Errorf("%s.%s = %q, want %q", c.table, c.col, got, c.want)
		}
	}
	// The plaintext row was ciphertext all along; it is encrypted now.
	plainStored := stored(t, pool, org, "connector_credentials", "encrypted_payload", plainConnector)
	if !bytes.HasPrefix(plainStored, ConnectorEnvelope) {
		t.Fatal("the pre-encryption credential was left in the clear")
	}
	if got := open(plainStored[len(ConnectorEnvelope):]); got != `{"api_key":"plaintext"}` {
		t.Errorf("sealed plaintext credential = %q", got)
	}

	// Idempotent: a second pass rewrites nothing. Compared value by value
	// rather than by count, because the counts also cover other suites' rows.
	before := stored(t, pool, org, "provider_settings", "api_key_encrypted", providerID)
	again := newResult()
	for _, col := range Columns {
		runCtx := ctx
		if !col.Global {
			runCtx = orgCtx
		}
		if err := walk(runCtx, pool, rotated, col, false, again); err != nil {
			t.Fatalf("second walk: %v", err)
		}
	}
	if got := again.Resealed[key("provider_settings", "api_key_encrypted")]; got != 0 {
		t.Errorf("a second pass resealed %d values that were already current", got)
	}
	if after := stored(t, pool, org, "provider_settings", "api_key_encrypted", providerID); !bytes.Equal(before, after) {
		t.Error("a second pass rewrote a value that was already on the current key")
	}

	// And nothing is written at all in a dry run.
	dry := newResult()
	if err := walk(orgCtx, pool, rotated, Columns[0], true, dry); err != nil {
		t.Fatal(err)
	}
	if after := stored(t, pool, org, "provider_settings", "api_key_encrypted", providerID); !bytes.Equal(before, after) {
		t.Error("a dry run wrote to the database")
	}
}

// A value sealed under a key the process no longer holds is reported, not
// overwritten. This is the case a rotation is run to discover: it names the
// rows the old key is still needed for, and it must not destroy them.
func TestResealReportsUnopenableValues(t *testing.T) {
	pool := postgrestest.Pool(t)
	org := seedOrg(t, pool, "credential rotation gaps")
	orgCtx := postgres.WithOrgID(context.Background(), org)

	// Sealed by a key that is not in the ring the walk holds.
	stranger, err := security.NewCipher("a-key-nobody-configured")
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	enc, err := stranger.EncryptString("orphaned")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(orgCtx, `INSERT INTO ai_accounts (id, org_id, provider, label, api_key_enc, position)
		VALUES ($1, $2, 'openai', 'Orphan', $3, 0)`, id, org, enc); err != nil {
		t.Fatalf("seed: %v", err)
	}

	rotated := ring(t, security.KeyEntry{Version: 2, Key: "the-new-key"}, security.KeyEntry{Version: 1, Key: "the-original-key"})
	res := newResult()
	if err := walk(orgCtx, pool, rotated, Column{Table: "ai_accounts", Name: "api_key_enc"}, false, res); err != nil {
		t.Fatalf("walk: %v", err)
	}
	if res.FailedTotal() != 1 {
		t.Fatalf("failed=%d, want 1 (%v)", res.FailedTotal(), res.Failures())
	}
	// The failure names the row and not its value.
	msg := res.Failures()[0].Error()
	if !strings.Contains(msg, id.String()) {
		t.Errorf("the failure does not name the row: %s", msg)
	}
	if strings.Contains(msg, "orphaned") {
		t.Errorf("the failure leaks the credential: %s", msg)
	}
	// And the row is untouched.
	if got := stored(t, pool, org, "ai_accounts", "api_key_enc", id); !bytes.Equal(got, enc) {
		t.Error("an unreadable value was overwritten instead of reported")
	}
	// A value that is not ciphertext at all is a failure too, not a silent
	// rewrite: this column never held plaintext.
	junkID := uuid.New()
	if _, err := pool.Exec(orgCtx, `INSERT INTO ai_accounts (id, org_id, provider, label, api_key_enc, position)
		VALUES ($1, $2, 'openai', 'Junk', $3, 1)`, junkID, org, []byte("not-ciphertext")); err != nil {
		t.Fatalf("seed: %v", err)
	}
	second := newResult()
	if err := walk(orgCtx, pool, rotated, Column{Table: "ai_accounts", Name: "api_key_enc"}, false, second); err != nil {
		t.Fatal(err)
	}
	// Both rows, on a fresh walk: the orphan is reported again every time,
	// which is what makes a non-zero exit a statement about the database
	// rather than about this run.
	if second.FailedTotal() != 2 {
		t.Fatalf("failed=%d, want 2 (%v)", second.FailedTotal(), second.Failures())
	}
	named := false
	for _, f := range second.Failures() {
		if strings.Contains(f.Error(), junkID.String()) {
			named = true
		}
	}
	if !named {
		t.Errorf("the non-ciphertext row was not named: %v", second.Failures())
	}
	if got := stored(t, pool, org, "ai_accounts", "api_key_enc", junkID); !bytes.Equal(got, []byte("not-ciphertext")) {
		t.Error("a non-ciphertext value was rewritten")
	}
}

// Every bytea column in the schema is either a registered credential or
// nothing at all — which is the state today, and the invariant worth keeping:
// an unregistered encrypted column keeps working until the day the old key is
// removed, and then does not, silently, in production.
func TestEveryByteaColumnIsRegistered(t *testing.T) {
	pool := postgrestest.Pool(t)

	rows, err := pool.Query(context.Background(), `
		SELECT c.relname, a.attname
		FROM pg_attribute a
		JOIN pg_class c ON c.oid = a.attrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_type ty ON ty.oid = a.atttypid
		WHERE n.nspname = 'public' AND c.relkind = 'r'
		  AND ty.typname = 'bytea' AND a.attnum > 0 AND NOT a.attisdropped
		ORDER BY c.relname, a.attname`)
	if err != nil {
		t.Fatalf("enumerate bytea columns: %v", err)
	}
	defer rows.Close()

	registered := map[string]bool{}
	for _, c := range Columns {
		registered[c.Table+"."+c.Name] = true
	}
	found := map[string]bool{}
	for rows.Next() {
		var table, col string
		if err := rows.Scan(&table, &col); err != nil {
			t.Fatalf("scan: %v", err)
		}
		// Test scaffolding, as in the RLS coverage test: another package may
		// have a probe table up while this one enumerates the catalog.
		if strings.HasPrefix(table, "zz_") {
			continue
		}
		found[table+"."+col] = true
		if !registered[table+"."+col] {
			t.Errorf("%s.%s holds bytes and is not in credentialrotation.Columns; "+
				"register it if it is encrypted, or say why it is not", table, col)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("enumerate bytea columns: %v", err)
	}
	if len(found) == 0 {
		t.Fatal("no bytea columns found — the catalog query is wrong, not the schema")
	}
	for _, c := range Columns {
		if !found[c.Table+"."+c.Name] {
			t.Errorf("credentialrotation.Columns names %s.%s, which is not a bytea column in this schema", c.Table, c.Name)
		}
	}
}

// The registry's account of the connector envelope has to be the bytes
// connector/infrastructure actually writes; the walk strips this prefix and
// treats a value without it as plaintext, so a drift between the two would
// either destroy credentials or leave them in the clear.
func TestEnvelopeMatchesConnectorCipher(t *testing.T) {
	if string(ConnectorEnvelope) != "enc:v1:" {
		t.Fatalf("ConnectorEnvelope = %q; connector/infrastructure seals with %q", ConnectorEnvelope, "enc:v1:")
	}
}

func TestResealNeedsBothCipherAndPool(t *testing.T) {
	c := ring(t, security.KeyEntry{Version: 1, Key: "k"})
	if _, err := Reseal(context.Background(), nil, c, false); err == nil {
		t.Error("a walk with no pool must fail rather than report an empty rotation")
	}
	if _, err := Reseal(context.Background(), postgrestest.Pool(t), nil, false); err == nil {
		t.Error("a walk with no key must fail rather than skip every value")
	}
}
