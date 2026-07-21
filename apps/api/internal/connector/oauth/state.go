package oauth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	stateIssuer  = "company-brain-connector-oauth"
	statePurpose = "connector_oauth_state"
	stateTTL     = 10 * time.Minute
)

// stateClaims is deliberately its own type, not a reuse of the session
// JWTClaims — a distinct issuer/purpose/signing call means a real user
// session token can never be replayed as OAuth state, and this short-lived
// state token can never be replayed as a session token, even though both
// happen to be signed with the same secret (JWT_SECRET).
type stateClaims struct {
	OrgID    uuid.UUID `json:"org_id"`
	UserID   uuid.UUID `json:"user_id"`
	Provider string    `json:"provider"`
	Purpose  string    `json:"purpose"`
	jwt.RegisteredClaims
}

// StateSigner signs and verifies the OAuth "state" parameter: who started
// this authorization flow (org + user) and which specific connector they
// meant to connect, tamper-proof and short-lived, so the callback can
// attach the resulting connector to the right tenant without trusting
// anything the client (or an attacker) supplies directly.
//
// The provider claim matters because several connector types share one
// OAuth app: Teams/OneDrive/Outlook/SharePoint are all "microsoft" as far
// as the redirect_uri and token exchange are concerned (that's the single
// Entra app registration), but the callback still needs to know which of
// those four the user actually clicked "Connect" on — the URL alone can't
// carry that, since the redirect_uri is fixed by what's registered with
// the provider.
type StateSigner struct {
	secret []byte
}

func NewStateSigner(secret string) (*StateSigner, error) {
	if len(secret) < 32 {
		return nil, errors.New("oauth state signing secret must be at least 32 characters")
	}
	return &StateSigner{secret: []byte(secret)}, nil
}

func (s *StateSigner) Sign(orgID, userID uuid.UUID, providerName string) (string, error) {
	now := time.Now()
	claims := stateClaims{
		OrgID:    orgID,
		UserID:   userID,
		Provider: providerName,
		Purpose:  statePurpose,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    stateIssuer,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(stateTTL)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(s.secret)
	if err != nil {
		return "", fmt.Errorf("failed to sign oauth state: %w", err)
	}
	return signed, nil
}

// Verify returns the org/user/provider that initiated the flow, or an error
// if the state is missing, expired, tampered with, or wasn't minted by Sign
// (a forged or replayed value from anywhere else fails the issuer/purpose
// check even if someone guessed a structurally similar token).
func (s *StateSigner) Verify(state string) (orgID, userID uuid.UUID, providerName string, err error) {
	claims := &stateClaims{}
	token, err := jwt.ParseWithClaims(state, claims,
		func(t *jwt.Token) (interface{}, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(stateIssuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return uuid.Nil, uuid.Nil, "", fmt.Errorf("invalid oauth state: %w", err)
	}
	if !token.Valid || claims.Purpose != statePurpose {
		return uuid.Nil, uuid.Nil, "", errors.New("invalid oauth state")
	}
	return claims.OrgID, claims.UserID, claims.Provider, nil
}
