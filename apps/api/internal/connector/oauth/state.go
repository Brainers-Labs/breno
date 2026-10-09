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
	// ConnectorID names the exact connector row this flow is authorized to
	// rebind. It is set only for a reconnect of an existing connector, and
	// only after the caller has proven the row belongs to their org (see
	// ConnectorHandler.Authorize). It is the zero UUID for a first-time
	// connect — and for every state token minted before this claim existed,
	// which Verify returns as uuid.Nil rather than rejecting, so an
	// AuthCodeURL round trip spanning a deploy is never stranded mid-consent.
	ConnectorID uuid.UUID `json:"connector_id"`
	Purpose     string    `json:"purpose"`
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
//
// The connector-id claim goes one step further: when a workspace already has
// more than one connector on the same provider (two Google Drives, the four
// Microsoft connectors), matching the callback on (org, provider) alone can
// silently rebind the wrong row or create a duplicate beside the one the
// user was fixing. The signed state is the only thing that survives the trip
// through the provider, so a reconnect names its row there — and the callback
// re-checks that row against the org before using it.
type StateSigner struct {
	secret []byte
}

func NewStateSigner(secret string) (*StateSigner, error) {
	if len(secret) < 32 {
		return nil, errors.New("oauth state signing secret must be at least 32 characters")
	}
	return &StateSigner{secret: []byte(secret)}, nil
}

// Sign mints the tamper-proof state token. connectorID is the specific
// connector row a reconnect is authorized to rebind, or uuid.Nil for a
// first-time connect (the caller must have already verified that any
// non-nil connectorID belongs to orgID).
func (s *StateSigner) Sign(orgID, userID uuid.UUID, providerName string, connectorID uuid.UUID) (string, error) {
	now := time.Now()
	claims := stateClaims{
		OrgID:       orgID,
		UserID:      userID,
		Provider:    providerName,
		ConnectorID: connectorID,
		Purpose:     statePurpose,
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

// Verify returns the org/user/provider that initiated the flow plus the
// connector it named (uuid.Nil when the state predates the connector_id
// claim, or was minted for a first-time connect), or an error if the state
// is missing, expired, tampered with, or wasn't minted by Sign (a forged or
// replayed value from anywhere else fails the issuer/purpose check even if
// someone guessed a structurally similar token).
func (s *StateSigner) Verify(state string) (orgID, userID uuid.UUID, providerName string, connectorID uuid.UUID, err error) {
	claims := &stateClaims{}
	token, err := jwt.ParseWithClaims(state, claims,
		func(t *jwt.Token) (interface{}, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(stateIssuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return uuid.Nil, uuid.Nil, "", uuid.Nil, fmt.Errorf("invalid oauth state: %w", err)
	}
	if !token.Valid || claims.Purpose != statePurpose {
		return uuid.Nil, uuid.Nil, "", uuid.Nil, errors.New("invalid oauth state")
	}
	return claims.OrgID, claims.UserID, claims.Provider, claims.ConnectorID, nil
}
