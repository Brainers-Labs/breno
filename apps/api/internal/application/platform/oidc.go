package platform

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
)

// OIDCClaims is the subset of standard OIDC ID-token claims we consume for
// SSO. Email is the join key to a provisioned user.
type OIDCClaims struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	Subject       string `json:"sub"`
}

// TokenVerifier abstracts ID-token verification so the claim-mapping logic
// can be tested without a live IdP.
type TokenVerifier interface {
	Verify(ctx context.Context, rawIDToken string) (*OIDCClaims, error)
}

// OIDCAuthenticator verifies ID tokens against a configured issuer using the
// issuer's published JWKS (signature, issuer, audience, and expiry are all
// checked by go-oidc).
type OIDCAuthenticator struct {
	verifier *oidc.IDTokenVerifier
	front    OIDCFrontChannel
}

// OIDCFrontChannel is the non-secret configuration a browser needs to start
// the SSO front-channel flow (redirect to the IdP and return with an ID
// token). Everything here is public by design — no client secret exists.
type OIDCFrontChannel struct {
	Issuer                string `json:"issuer"`
	ClientID              string `json:"client_id"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
}

// NewOIDCAuthenticator performs OIDC discovery against the issuer and returns
// an authenticator bound to the given client (audience). It is a no-op-safe
// error when SSO is unconfigured.
func NewOIDCAuthenticator(ctx context.Context, issuer, clientID string) (*OIDCAuthenticator, error) {
	if issuer == "" || clientID == "" {
		return nil, errors.New("oidc: OIDC_ISSUER and OIDC_CLIENT_ID must both be set to enable SSO")
	}
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, fmt.Errorf("oidc: discovery failed for %q: %w", issuer, err)
	}
	return &OIDCAuthenticator{
		verifier: provider.Verifier(&oidc.Config{ClientID: clientID}),
		front: OIDCFrontChannel{
			Issuer:                issuer,
			ClientID:              clientID,
			AuthorizationEndpoint: provider.Endpoint().AuthURL,
		},
	}, nil
}

// FrontChannel returns the public IdP config discovered from the issuer.
func (a *OIDCAuthenticator) FrontChannel() OIDCFrontChannel {
	return a.front
}

// Verify checks the token's signature/issuer/audience/expiry and returns its
// claims. A verified but unverified-email token is rejected: we will not
// federate an identity the IdP itself hasn't confirmed owns the address.
func (a *OIDCAuthenticator) Verify(ctx context.Context, rawIDToken string) (*OIDCClaims, error) {
	idToken, err := a.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return nil, fmt.Errorf("oidc: token verification failed: %w", err)
	}
	var claims OIDCClaims
	if err := idToken.Claims(&claims); err != nil {
		return nil, fmt.Errorf("oidc: failed to parse claims: %w", err)
	}
	claims.Email = strings.ToLower(strings.TrimSpace(claims.Email))
	if claims.Email == "" {
		return nil, errors.New("oidc: token has no email claim")
	}
	if !claims.EmailVerified {
		return nil, errors.New("oidc: email is not verified by the identity provider")
	}
	return &claims, nil
}
