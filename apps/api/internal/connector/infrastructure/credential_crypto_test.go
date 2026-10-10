package infrastructure

import (
	"bytes"
	"errors"
	"testing"

	"company-brain/api/internal/credentialrotation"
	"company-brain/api/internal/security"
)

// The prefix this package writes and the prefix the re-seal walk strips are the
// same fact in two places. If they drift, the walk reads a sealed credential as
// though it were the plaintext row that predates encryption: it either destroys
// the credential or leaves it in the clear, under a column that looks fine.
func TestSealedPrefixMatchesTheRotationRegistry(t *testing.T) {
	if !bytes.Equal(sealedCredentialPrefix, credentialrotation.ConnectorEnvelope) {
		t.Fatalf("sealCredential writes %q but credentialrotation.ConnectorEnvelope is %q",
			sealedCredentialPrefix, credentialrotation.ConnectorEnvelope)
	}
}

func TestCredentialSealRoundTrip(t *testing.T) {
	c, err := security.NewCipher("test-key")
	if err != nil {
		t.Fatal(err)
	}
	plain := []byte(`{"access_token":"xoxb-secret","refresh_token":"r"}`)

	sealed, err := sealCredential(c, plain)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("xoxb-secret")) {
		t.Fatal("sealed credential still contains the plaintext token")
	}
	if !bytes.HasPrefix(sealed, sealedCredentialPrefix) {
		t.Fatalf("sealed credential missing %q prefix", sealedCredentialPrefix)
	}

	opened, err := openCredential(c, sealed)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(opened, plain) {
		t.Fatalf("round trip = %s, want %s", opened, plain)
	}
}

func TestCredentialLegacyPlaintextPassesThrough(t *testing.T) {
	c, _ := security.NewCipher("test-key")
	legacy := []byte(`{"api_key":"k"}`)
	opened, err := openCredential(c, legacy)
	if err != nil || !bytes.Equal(opened, legacy) {
		t.Fatalf("legacy row: got %s, %v", opened, err)
	}
}

func TestCredentialWithoutCipher(t *testing.T) {
	plain := []byte(`{"api_key":"k"}`)
	stored, err := sealCredential(nil, plain)
	if err != nil || !bytes.Equal(stored, plain) {
		t.Fatalf("no-cipher seal: got %s, %v", stored, err)
	}

	c, _ := security.NewCipher("test-key")
	sealed, _ := sealCredential(c, plain)
	if _, err := openCredential(nil, sealed); !errors.Is(err, ErrCredentialKeyMissing) {
		t.Fatalf("opening sealed row without key: err = %v, want ErrCredentialKeyMissing", err)
	}
}

func TestCredentialWrongKeyFails(t *testing.T) {
	a, _ := security.NewCipher("key-a")
	b, _ := security.NewCipher("key-b")
	sealed, _ := sealCredential(a, []byte(`{"api_key":"k"}`))
	if _, err := openCredential(b, sealed); err == nil {
		t.Fatal("expected decryption with the wrong key to fail")
	}
}
