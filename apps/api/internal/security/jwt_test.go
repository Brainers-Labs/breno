package security

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const testSecret = "test-secret-that-is-long-enough-for-hmac-use"

func newTestProvider(t *testing.T) *JWTProvider {
	t.Helper()
	p, err := NewJWTProvider(testSecret)
	if err != nil {
		t.Fatalf("unexpected error creating provider: %v", err)
	}
	return p
}

func TestNewJWTProvider_RejectsEmptySecret(t *testing.T) {
	if _, err := NewJWTProvider(""); err == nil {
		t.Fatal("expected error for empty secret, got nil")
	}
}

func TestNewJWTProvider_RejectsShortSecret(t *testing.T) {
	if _, err := NewJWTProvider("short"); err == nil {
		t.Fatal("expected error for short secret, got nil")
	}
}

func TestGenerateAndVerify_RoundTrip(t *testing.T) {
	p := newTestProvider(t)
	userID := uuid.New()
	orgID := uuid.New()

	token, err := p.GenerateToken(JWTClaims{
		UserID:         userID,
		OrganizationID: orgID,
		Role:           "Standard User",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	claims, err := p.VerifyToken(token)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if claims.UserID != userID {
		t.Errorf("user id mismatch: got %s want %s", claims.UserID, userID)
	}
	if claims.OrganizationID != orgID {
		t.Errorf("org id mismatch: got %s want %s", claims.OrganizationID, orgID)
	}
}

func TestVerifyToken_RejectsExpired(t *testing.T) {
	p := newTestProvider(t)
	token, err := p.GenerateToken(JWTClaims{
		UserID:    uuid.New(),
		ExpiresAt: time.Now().Add(-time.Hour).Unix(),
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if _, err := p.VerifyToken(token); err == nil {
		t.Fatal("expected expired token to be rejected")
	}
}

func TestVerifyToken_RejectsTamperedSignature(t *testing.T) {
	p := newTestProvider(t)
	token, err := p.GenerateToken(JWTClaims{UserID: uuid.New()})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	parts := strings.Split(token, ".")
	tampered := parts[0] + "." + parts[1] + "." + "AAAA" + parts[2][4:]
	if _, err := p.VerifyToken(tampered); err == nil {
		t.Fatal("expected tampered token to be rejected")
	}
}

func TestVerifyToken_RejectsWrongSecret(t *testing.T) {
	p := newTestProvider(t)
	other, err := NewJWTProvider("a-completely-different-secret-also-long-enough")
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	token, err := other.GenerateToken(JWTClaims{UserID: uuid.New()})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if _, err := p.VerifyToken(token); err == nil {
		t.Fatal("expected token signed with different secret to be rejected")
	}
}

func TestVerifyToken_RejectsNoneAlgorithm(t *testing.T) {
	p := newTestProvider(t)
	unsigned := jwt.NewWithClaims(jwt.SigningMethodNone, &JWTClaims{UserID: uuid.New()})
	token, err := unsigned.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("sign none: %v", err)
	}
	if _, err := p.VerifyToken(token); err == nil {
		t.Fatal("expected alg=none token to be rejected")
	}
}

func TestVerifyToken_RejectsWrongIssuer(t *testing.T) {
	p := newTestProvider(t)
	claims := &JWTClaims{
		UserID: uuid.New(),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "some-other-service",
			Audience:  jwt.ClaimStrings{tokenAudience},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if _, err := p.VerifyToken(token); err == nil {
		t.Fatal("expected wrong-issuer token to be rejected")
	}
}
