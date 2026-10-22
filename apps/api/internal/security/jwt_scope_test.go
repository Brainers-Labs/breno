package security

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func scopedToken(t *testing.T, p *JWTProvider, scope string) string {
	t.Helper()
	tok, err := p.GenerateToken(JWTClaims{
		UserID: uuid.New(), OrganizationID: uuid.New(), SessionID: uuid.New(),
		Scope: scope, ExpiresAt: time.Now().Add(UploadTokenTTL).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// A scoped token is not a session token: every caller of VerifyToken (the whole
// API) must refuse it, or an upload token would work as a login.
func TestVerifyToken_RejectsScopedTokens(t *testing.T) {
	p := newTestProvider(t)
	if _, err := p.VerifyToken(scopedToken(t, p, ScopeUpload)); err == nil {
		t.Fatal("VerifyToken accepted an upload-scoped token")
	}
}

func TestVerifyScopedToken(t *testing.T) {
	p := newTestProvider(t)
	if c, err := p.VerifyScopedToken(scopedToken(t, p, ScopeUpload), ScopeUpload); err != nil || c.Scope != ScopeUpload {
		t.Fatalf("matching scope refused: %v", err)
	}
	if _, err := p.VerifyScopedToken(scopedToken(t, p, "other"), ScopeUpload); err == nil {
		t.Error("a token for another scope was accepted")
	}
	// A normal session token must not pass as a scoped one, nor an empty scope match.
	plain, _ := p.GenerateToken(JWTClaims{UserID: uuid.New(), OrganizationID: uuid.New(), ExpiresAt: time.Now().Add(time.Minute).Unix()})
	if _, err := p.VerifyScopedToken(plain, ScopeUpload); err == nil {
		t.Error("an unscoped token was accepted as an upload token")
	}
	if _, err := p.VerifyScopedToken(plain, ""); err == nil {
		t.Error("an empty scope must never match")
	}
	expired, _ := p.GenerateToken(JWTClaims{UserID: uuid.New(), Scope: ScopeUpload, ExpiresAt: time.Now().Add(-time.Minute).Unix()})
	if _, err := p.VerifyScopedToken(expired, ScopeUpload); err == nil {
		t.Error("an expired upload token was accepted")
	}
}
