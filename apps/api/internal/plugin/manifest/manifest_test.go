package manifest

import (
	"crypto/ed25519"
	"encoding/hex"
	"testing"
)

func validManifest() *PluginManifest {
	return &PluginManifest{
		Name:       "my-plugin",
		Version:    "1.0.0",
		Executable: "my-plugin-bin",
		Requires:   PluginRequires{Brainers: ">=1.0.0"},
	}
}

func TestValidateManifest_AcceptsAValidManifest(t *testing.T) {
	if err := ValidateManifest(validManifest()); err != nil {
		t.Errorf("expected a valid manifest to pass, got: %v", err)
	}
}

func TestValidateManifest_RequiresName(t *testing.T) {
	m := validManifest()
	m.Name = ""
	if err := ValidateManifest(m); err == nil {
		t.Error("expected an error for a missing name")
	}
}

func TestValidateManifest_RequiresVersion(t *testing.T) {
	m := validManifest()
	m.Version = ""
	if err := ValidateManifest(m); err == nil {
		t.Error("expected an error for a missing version")
	}
}

func TestValidateManifest_RequiresExecutable(t *testing.T) {
	m := validManifest()
	m.Executable = ""
	if err := ValidateManifest(m); err == nil {
		t.Error("expected an error for a missing executable")
	}
}

func TestValidateManifest_RequiresBrainersCompatibility(t *testing.T) {
	m := validManifest()
	m.Requires.Brainers = ""
	if err := ValidateManifest(m); err == nil {
		t.Error("expected an error for a missing requires.brainers bound")
	}
}

func TestVerifySignature_RejectsUnsignedManifest(t *testing.T) {
	m := validManifest()
	if _, err := VerifySignature(m, "00"); err == nil {
		t.Error("expected an error verifying a manifest with no signature")
	}
}

func TestVerifySignature_RejectsInvalidPublicKeyHex(t *testing.T) {
	m := validManifest()
	m.Signature = "aabbcc"
	if _, err := VerifySignature(m, "not-hex!!"); err == nil {
		t.Error("expected an error for a malformed public key hex string")
	}
}

func TestVerifySignature_RejectsInvalidSignatureHex(t *testing.T) {
	m := validManifest()
	m.Signature = "not-hex!!"
	pub, _, _ := ed25519.GenerateKey(nil)
	if _, err := VerifySignature(m, hex.EncodeToString(pub)); err == nil {
		t.Error("expected an error for a malformed signature hex string")
	}
}

func TestVerifySignature_RejectsWrongSignature(t *testing.T) {
	m := validManifest()
	pub, _, _ := ed25519.GenerateKey(nil)
	// A signature for different data entirely — same length, wrong bytes.
	otherPub, otherPriv, _ := ed25519.GenerateKey(nil)
	_ = otherPub
	wrongSig := ed25519.Sign(otherPriv, []byte("some-other-payload"))
	m.Signature = hex.EncodeToString(wrongSig)

	ok, err := VerifySignature(m, hex.EncodeToString(pub))
	if err == nil || ok {
		t.Error("expected verification to fail for a signature made with a different key over different data")
	}
}

func TestVerifySignature_AcceptsAGenuineSignature(t *testing.T) {
	m := validManifest()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("failed to generate test keypair: %v", err)
	}
	sig := ed25519.Sign(priv, []byte(m.Name+"@"+m.Version))
	m.Signature = hex.EncodeToString(sig)

	ok, err := VerifySignature(m, hex.EncodeToString(pub))
	if err != nil {
		t.Fatalf("unexpected error verifying a genuine signature: %v", err)
	}
	if !ok {
		t.Error("expected a genuine signature to verify as true")
	}
}
