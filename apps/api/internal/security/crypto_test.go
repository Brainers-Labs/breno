package security

import "testing"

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
