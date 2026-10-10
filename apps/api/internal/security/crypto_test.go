package security

import (
	"errors"
	"strings"
	"testing"
)

func TestCipher_RoundTrip(t *testing.T) {
	c, err := NewCipher("a-test-encryption-key-of-any-length")
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	plain := "sk-super-secret-provider-key-12345"
	enc, err := c.EncryptString(plain)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if string(enc) == plain {
		t.Fatal("ciphertext equals plaintext — not encrypted")
	}
	got, err := c.DecryptString(enc)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if got != plain {
		t.Fatalf("round-trip mismatch: got %q want %q", got, plain)
	}
}

func TestCipher_WrongKeyFails(t *testing.T) {
	a, _ := NewCipher("key-one")
	b, _ := NewCipher("key-two")
	enc, _ := a.EncryptString("secret")
	if _, err := b.Decrypt(enc); err == nil {
		t.Fatal("decrypt with the wrong key should fail (GCM auth)")
	}
}

func TestCipher_NonceUnique(t *testing.T) {
	c, _ := NewCipher("k")
	e1, _ := c.EncryptString("same")
	e2, _ := c.EncryptString("same")
	if string(e1) == string(e2) {
		t.Fatal("identical plaintext produced identical ciphertext — nonce not random")
	}
}

func TestNewCipher_EmptyKey(t *testing.T) {
	if _, err := NewCipher(""); err != ErrNoEncryptionKey {
		t.Fatalf("expected ErrNoEncryptionKey, got %v", err)
	}
}

// ── Key rotation ───────────────────────────────────────────────────────────
//
// The property a rotation rests on: a value sealed before the new key existed
// still opens afterwards, and a value written after it opens under the new key
// alone — so the old key can be deleted.

func TestCipher_RotationKeepsOldValuesReadable(t *testing.T) {
	old, _ := NewCipher("the-original-key")
	before, err := old.EncryptString("sk-ant-stored-last-year")
	if err != nil {
		t.Fatal(err)
	}
	// The ring the deployment runs with mid-rotation: the new key seals, the
	// old one is still held so nothing is unreadable.
	both, err := NewKeyring([]KeyEntry{{Version: 2, Key: "the-new-key"}, {Version: 1, Key: "the-original-key"}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := both.DecryptString(before)
	if err != nil {
		t.Fatalf("a value sealed before the rotation must still open: %v", err)
	}
	if got != "sk-ant-stored-last-year" {
		t.Fatalf("round trip across keys: %q", got)
	}

	// Once re-sealed, the old key is no longer needed — which is the whole
	// point, and what cmd/reseal is for.
	after, changed, err := both.Reseal(before)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("a v1 value must report that it needs re-sealing")
	}
	if _, ok := both.Version(after); !ok {
		t.Fatal("Version must recognize a sealed value")
	}
	if v, _ := both.Version(after); v != 2 {
		t.Fatalf("re-sealed value carries version %d, want 2", v)
	}
	onlyNew, _ := NewKeyring([]KeyEntry{{Version: 2, Key: "the-new-key"}})
	if got, err := onlyNew.DecryptString(after); err != nil || got != "sk-ant-stored-last-year" {
		t.Fatalf("after re-sealing, the new key alone must open it: %q %v", got, err)
	}
	// And the old ciphertext stays unreadable without the old key, so the
	// rotation is what made the difference and not something weaker.
	if _, err := onlyNew.Decrypt(before); err == nil {
		t.Fatal("the un-rotated ciphertext must not open under the new key")
	}
}

func TestCipher_ResealIsIdempotent(t *testing.T) {
	both, _ := NewKeyring([]KeyEntry{{Version: 2, Key: "new"}, {Version: 1, Key: "old"}})
	enc, err := both.EncryptString("current")
	if err != nil {
		t.Fatal(err)
	}
	again, changed, err := both.Reseal(enc)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("a value already on the current key must not be rewritten")
	}
	if string(again) != string(enc) {
		t.Fatal("Reseal returned different bytes for an unchanged value")
	}
	if both.NeedsReseal(enc) {
		t.Fatal("a current value must not report NeedsReseal")
	}
}

func TestCipher_UnknownKeyVersionIsRefused(t *testing.T) {
	three, _ := NewKeyring([]KeyEntry{{Version: 3, Key: "third"}})
	enc, err := three.EncryptString("sealed elsewhere")
	if err != nil {
		t.Fatal(err)
	}
	// A deployment that already dropped key 3: it must say so, naming the
	// version, rather than failing as a generic authentication error.
	one, _ := NewKeyring([]KeyEntry{{Version: 1, Key: "first"}})
	if _, err := one.Decrypt(enc); !errors.Is(err, ErrUnknownKeyVersion) {
		t.Fatalf("expected ErrUnknownKeyVersion, got %v", err)
	} else if !strings.Contains(err.Error(), "3") {
		t.Fatalf("the error must name the missing version: %v", err)
	}
}

func TestParseKeyList(t *testing.T) {
	entries, err := ParseKeyList("2:new-key, 1:old-key")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Version != 2 || entries[0].Key != "new-key" || entries[1].Version != 1 || entries[1].Key != "old-key" {
		t.Fatalf("%+v", entries)
	}
	c, err := NewKeyring(entries)
	if err != nil {
		t.Fatal(err)
	}
	if c.CurrentVersion() != 2 {
		t.Fatalf("the first key in the list is the one new writes use; got version %d", c.CurrentVersion())
	}
	// A key may contain the separator; only the first colon splits.
	if e, err := ParseKeyList("1:a:b"); err != nil || e[0].Key != "a:b" {
		t.Fatalf("a key containing ':' must survive: %+v %v", e, err)
	}
	for _, bad := range []string{"no-version", "0:key", "999:key", "x:key", ""} {
		if _, err := ParseKeyList(bad); err == nil {
			t.Errorf("ParseKeyList(%q) must fail", bad)
		}
	}
	// The same version twice is a misconfiguration, not a preference: one key
	// silently loses, and the values it wrote become unreadable.
	if _, err := NewKeyring([]KeyEntry{{Version: 1, Key: "a"}, {Version: 1, Key: "b"}}); err == nil {
		t.Error("a duplicated key version must be refused")
	}
	if _, err := NewKeyring([]KeyEntry{{Version: 1, Key: "  "}}); err == nil {
		t.Error("an empty key must be refused")
	}
}

func TestNewCipherFromEnv(t *testing.T) {
	// The list form wins over the single key, so a deployment can move to it
	// without unlinking anything.
	t.Setenv("CREDENTIAL_ENCRYPTION_KEY", "single")
	t.Setenv("CREDENTIAL_ENCRYPTION_KEYS", "2:second,1:first")
	c, err := NewCipherFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if c.CurrentVersion() != 2 {
		t.Fatalf("the list form must be used when both are set; current version %d", c.CurrentVersion())
	}
	old, _ := NewCipher("first")
	enc, _ := old.EncryptString("x")
	if got, err := c.DecryptString(enc); err != nil || got != "x" {
		t.Fatalf("the keys from the list must open their values: %q %v", got, err)
	}

	// The single-key form still works, as version 1: an existing deployment
	// changes nothing until it wants to rotate.
	t.Setenv("CREDENTIAL_ENCRYPTION_KEYS", "")
	c, err = NewCipherFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if c.CurrentVersion() != LegacyKeyVersion {
		t.Fatalf("CREDENTIAL_ENCRYPTION_KEY is key version %d", c.CurrentVersion())
	}
	legacy, _ := NewCipher("single")
	legacyEnc, _ := legacy.EncryptString("y")
	if got, err := c.DecryptString(legacyEnc); err != nil || got != "y" {
		t.Fatalf("a value written before versioning must still open: %q %v", got, err)
	}

	t.Setenv("CREDENTIAL_ENCRYPTION_KEY", "")
	if _, err := NewCipherFromEnv(); !errors.Is(err, ErrNoEncryptionKey) {
		t.Fatalf("no key at all must be ErrNoEncryptionKey, got %v", err)
	}
}

// A value written before versioning has no marker at all; it is version 1, and
// a deployment that has moved to a ring without version 1 must say so instead
// of reporting a corrupt credential.
func TestCipher_LegacyBlobNeedsKeyOne(t *testing.T) {
	v1, _ := NewCipher("original")
	legacy, err := v1.EncryptString("legacy")
	if err != nil {
		t.Fatal(err)
	}
	// Strip the marker a modern cipher would have written, leaving exactly the
	// bytes the old single-key cipher produced.
	body := legacy[len("kb2:")+1:]
	if v, _ := v1.Version(body); v != LegacyKeyVersion {
		t.Fatalf("an unmarked blob is version %d", v)
	}
	if got, err := v1.DecryptString(body); err != nil || got != "legacy" {
		t.Fatalf("legacy blob must open under key 1: %q %v", got, err)
	}
	// The marker must not be mistakable for plaintext: a blob that happens to
	// begin with it is a decrypt error, never a silent pass-through.
	if _, err := v1.Decrypt([]byte("kb2:\x09tooshort")); err == nil {
		t.Fatal("a malformed marked blob must fail")
	}
}
