package platform

import (
	"context"
	"errors"
	"testing"
)

// stubVerifier lets us exercise LoginWithOIDC's gating without a live IdP.
type stubVerifier struct {
	claims *OIDCClaims
	err    error
}

func (s *stubVerifier) Verify(ctx context.Context, raw string) (*OIDCClaims, error) {
	return s.claims, s.err
}

func TestLoginWithOIDC_UnconfiguredIsRejected(t *testing.T) {
	svc := &AuthService{} // no verifier set
	if _, err := svc.LoginWithOIDC(context.Background(), "tok", "", "", "", "", ""); err == nil {
		t.Fatal("expected SSO-not-configured error when no verifier is set")
	}
}

func TestLoginWithOIDC_InvalidTokenIsRejected(t *testing.T) {
	svc := &AuthService{oidc: &stubVerifier{err: errors.New("bad signature")}}
	// pg is nil, but verification fails before any DB access, so this must
	// return the auth error without panicking.
	if _, err := svc.LoginWithOIDC(context.Background(), "tok", "", "", "", "", ""); err == nil {
		t.Fatal("expected invalid-token rejection")
	}
}
