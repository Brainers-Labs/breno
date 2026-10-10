package security

import (
	"testing"
	"time"
)

// RFC 6238 Appendix B test vector (SHA1, secret "12345678901234567890"):
// at T=59s the 8-digit code is 94287082, so the 6-digit code is 287082.
func TestTOTPMatchesRFC6238Vector(t *testing.T) {
	secret := b32.EncodeToString([]byte("12345678901234567890"))
	got, err := TOTPCode(secret, time.Unix(59, 0))
	if err != nil {
		t.Fatal(err)
	}
	if got != "287082" {
		t.Fatalf("code at T=59: got %s, want 287082", got)
	}
	got, _ = TOTPCode(secret, time.Unix(1111111109, 0))
	if got != "081804" {
		t.Fatalf("code at T=1111111109: got %s, want 081804", got)
	}
}

func TestVerifyTOTPAllowsOneStepOfDrift(t *testing.T) {
	secret, err := NewTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	prev, _ := TOTPCode(secret, now.Add(-30*time.Second))
	if !VerifyTOTP(secret, prev, now) {
		t.Fatal("previous step should verify")
	}
	old, _ := TOTPCode(secret, now.Add(-90*time.Second))
	if VerifyTOTP(secret, old, now) && old != prev {
		t.Fatal("three steps old should not verify")
	}
	if VerifyTOTP(secret, "12345", now) || VerifyTOTP(secret, "", now) {
		t.Fatal("malformed codes must not verify")
	}
}

func TestRecoveryCodesAreUniqueAndHashed(t *testing.T) {
	codes, hashes, err := NewRecoveryCodes(8)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for i, c := range codes {
		if seen[c] {
			t.Fatalf("duplicate code %s", c)
		}
		seen[c] = true
		if HashRecoveryCode(c) != hashes[i] || HashRecoveryCode(" "+c+" ") != hashes[i] {
			t.Fatal("hash must match the code (trimmed)")
		}
	}
}
