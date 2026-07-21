package oauth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const testSecret = "a-test-secret-that-is-at-least-32-chars-long"

func TestStateSigner_SignAndVerifyRoundTrip(t *testing.T) {
	s, err := NewStateSigner(testSecret)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	orgID, userID := uuid.New(), uuid.New()

	token, err := s.Sign(orgID, userID, "onedrive")
	if err != nil {
		t.Fatalf("unexpected error signing: %v", err)
	}

	gotOrg, gotUser, gotProvider, err := s.Verify(token)
	if err != nil {
		t.Fatalf("unexpected error verifying: %v", err)
	}
	if gotOrg != orgID || gotUser != userID || gotProvider != "onedrive" {
		t.Errorf("got org=%s user=%s provider=%s, want org=%s user=%s provider=onedrive", gotOrg, gotUser, gotProvider, orgID, userID)
	}
}

func TestNewStateSigner_RejectsShortSecret(t *testing.T) {
	if _, err := NewStateSigner("too-short"); err == nil {
		t.Error("expected an error for a secret under 32 characters")
	}
}

func TestStateSigner_Verify_RejectsGarbage(t *testing.T) {
	s, _ := NewStateSigner(testSecret)
	if _, _, _, err := s.Verify("not-a-real-token"); err == nil {
		t.Error("expected an error verifying a garbage state string")
	}
}

func TestStateSigner_Verify_RejectsWrongSecret(t *testing.T) {
	signer1, _ := NewStateSigner(testSecret)
	signer2, _ := NewStateSigner("a-different-test-secret-at-least-32-chars")

	token, _ := signer1.Sign(uuid.New(), uuid.New(), "github")
	if _, _, _, err := signer2.Verify(token); err == nil {
		t.Error("expected verification to fail against a different signing secret")
	}
}

func TestStateSigner_Verify_RejectsExpiredState(t *testing.T) {
	s, _ := NewStateSigner(testSecret)

	// Hand-craft an already-expired token with the same claims shape,
	// rather than waiting 10 real minutes for stateTTL to elapse.
	claims := stateClaims{
		OrgID: uuid.New(), UserID: uuid.New(), Purpose: statePurpose,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    stateIssuer,
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-20 * time.Minute)),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-10 * time.Minute)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(testSecret))
	if err != nil {
		t.Fatalf("failed to craft test token: %v", err)
	}

	if _, _, _, err := s.Verify(signed); err == nil {
		t.Error("expected verification to fail for an expired state token")
	}
}

// A different purpose value (or a token from some other signer entirely
// using the same secret) must not be accepted as valid OAuth state — this
// is the whole reason stateClaims isn't the shared session JWTClaims type.
func TestStateSigner_Verify_RejectsWrongPurpose(t *testing.T) {
	claims := stateClaims{
		OrgID: uuid.New(), UserID: uuid.New(), Purpose: "something-else",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    stateIssuer,
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, _ := token.SignedString([]byte(testSecret))

	s, _ := NewStateSigner(testSecret)
	if _, _, _, err := s.Verify(signed); err == nil {
		t.Error("expected verification to reject a token with the wrong purpose claim")
	}
}
