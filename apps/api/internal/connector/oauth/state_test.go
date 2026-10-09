package oauth

import (
	"encoding/base64"
	"strings"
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

	// A first-time connect signs no connector id.
	token, err := s.Sign(orgID, userID, "onedrive", uuid.Nil)
	if err != nil {
		t.Fatalf("unexpected error signing: %v", err)
	}

	gotOrg, gotUser, gotProvider, gotConnector, err := s.Verify(token)
	if err != nil {
		t.Fatalf("unexpected error verifying: %v", err)
	}
	if gotOrg != orgID || gotUser != userID || gotProvider != "onedrive" {
		t.Errorf("got org=%s user=%s provider=%s, want org=%s user=%s provider=onedrive", gotOrg, gotUser, gotProvider, orgID, userID)
	}
	if gotConnector != uuid.Nil {
		t.Errorf("got connector=%s, want uuid.Nil for a first-time connect", gotConnector)
	}
}

// A reconnect signs the exact connector row it may rebind; the round trip
// must carry it back intact.
func TestStateSigner_SignAndVerifyRoundTrip_WithConnectorID(t *testing.T) {
	s, err := NewStateSigner(testSecret)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	orgID, userID, connectorID := uuid.New(), uuid.New(), uuid.New()

	token, err := s.Sign(orgID, userID, "onedrive", connectorID)
	if err != nil {
		t.Fatalf("unexpected error signing: %v", err)
	}

	gotOrg, gotUser, gotProvider, gotConnector, err := s.Verify(token)
	if err != nil {
		t.Fatalf("unexpected error verifying: %v", err)
	}
	if gotOrg != orgID || gotUser != userID || gotProvider != "onedrive" || gotConnector != connectorID {
		t.Errorf("got org=%s user=%s provider=%s connector=%s, want org=%s user=%s provider=onedrive connector=%s",
			gotOrg, gotUser, gotProvider, gotConnector, orgID, userID, connectorID)
	}
}

// A state token minted before the connector_id claim existed — the old
// stateClaims shape, with no connector_id key at all — must still verify.
// A deploy can land while an AuthCodeURL round trip is in flight, and a
// token that fails to verify strands the user on the provider's consent
// screen with no way back. Verify returning uuid.Nil is what makes the
// callback fall back to the (org, provider) match, i.e. the old behavior.
func TestStateSigner_Verify_AcceptsLegacyTokenWithoutConnectorID(t *testing.T) {
	orgID, userID := uuid.New(), uuid.New()

	// The pre-connector-id claims shape, signed with the same secret and
	// issuer Sign uses. Declared locally (rather than reusing stateClaims)
	// precisely so the payload has no connector_id field.
	legacyClaims := struct {
		OrgID    uuid.UUID `json:"org_id"`
		UserID   uuid.UUID `json:"user_id"`
		Provider string    `json:"provider"`
		Purpose  string    `json:"purpose"`
		jwt.RegisteredClaims
	}{
		OrgID:    orgID,
		UserID:   userID,
		Provider: "github",
		Purpose:  statePurpose,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    stateIssuer,
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, legacyClaims)
	signed, err := token.SignedString([]byte(testSecret))
	if err != nil {
		t.Fatalf("failed to craft legacy token: %v", err)
	}

	// Prove the crafted token really is legacy-shaped: its payload must not
	// mention connector_id at all.
	parts := strings.Split(signed, ".")
	if len(parts) != 3 {
		t.Fatalf("expected a three-part JWT, got %q", signed)
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("failed to decode token payload: %v", err)
	}
	if strings.Contains(string(payload), "connector_id") {
		t.Fatalf("legacy token unexpectedly carries a connector_id claim: %s", payload)
	}

	s, _ := NewStateSigner(testSecret)
	gotOrg, gotUser, gotProvider, gotConnector, err := s.Verify(signed)
	if err != nil {
		t.Fatalf("expected a legacy token without connector_id to verify, got: %v", err)
	}
	if gotOrg != orgID || gotUser != userID || gotProvider != "github" {
		t.Errorf("got org=%s user=%s provider=%s, want org=%s user=%s provider=github", gotOrg, gotUser, gotProvider, orgID, userID)
	}
	if gotConnector != uuid.Nil {
		t.Errorf("got connector=%s, want uuid.Nil for a legacy token with no connector_id claim", gotConnector)
	}
}

func TestNewStateSigner_RejectsShortSecret(t *testing.T) {
	if _, err := NewStateSigner("too-short"); err == nil {
		t.Error("expected an error for a secret under 32 characters")
	}
}

func TestStateSigner_Verify_RejectsGarbage(t *testing.T) {
	s, _ := NewStateSigner(testSecret)
	if _, _, _, _, err := s.Verify("not-a-real-token"); err == nil {
		t.Error("expected an error verifying a garbage state string")
	}
}

func TestStateSigner_Verify_RejectsWrongSecret(t *testing.T) {
	signer1, _ := NewStateSigner(testSecret)
	signer2, _ := NewStateSigner("a-different-test-secret-at-least-32-chars")

	token, _ := signer1.Sign(uuid.New(), uuid.New(), "github", uuid.Nil)
	if _, _, _, _, err := signer2.Verify(token); err == nil {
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

	if _, _, _, _, err := s.Verify(signed); err == nil {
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
	if _, _, _, _, err := s.Verify(signed); err == nil {
		t.Error("expected verification to reject a token with the wrong purpose claim")
	}
}
