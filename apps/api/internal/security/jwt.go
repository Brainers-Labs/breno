package security

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	tokenIssuer   = "company-brain-api"
	tokenAudience = "company-brain"
	// defaultTokenTTL applies when the caller does not set ExpiresAt.
	defaultTokenTTL = 15 * time.Minute
)

type JWTClaims struct {
	UserID           uuid.UUID `json:"user_id"`
	OrganizationID   uuid.UUID `json:"organization_id"`
	SessionID        uuid.UUID `json:"session_id"`
	IsSuperAdmin     bool      `json:"is_super_admin"`
	IsServiceAccount bool      `json:"is_service_account"`
	Role             string    `json:"role"`
	ExpiresAt        int64     `json:"-"`
	jwt.RegisteredClaims
}

type JWTProvider struct {
	secret []byte
}

// NewJWTProvider requires a non-empty secret: there is deliberately no
// fallback value, so the server cannot boot with a guessable signing key.
func NewJWTProvider(secretKey string) (*JWTProvider, error) {
	if secretKey == "" {
		return nil, errors.New("JWT_SECRET must be set — generate one with: openssl rand -base64 48")
	}
	if len(secretKey) < 32 {
		return nil, errors.New("JWT_SECRET must be at least 32 characters")
	}
	return &JWTProvider{secret: []byte(secretKey)}, nil
}

func (p *JWTProvider) GenerateToken(claims JWTClaims) (string, error) {
	now := time.Now()
	expiry := now.Add(defaultTokenTTL)
	if claims.ExpiresAt > 0 {
		expiry = time.Unix(claims.ExpiresAt, 0)
	}

	claims.RegisteredClaims = jwt.RegisteredClaims{
		Issuer:    tokenIssuer,
		Audience:  jwt.ClaimStrings{tokenAudience},
		Subject:   claims.UserID.String(),
		IssuedAt:  jwt.NewNumericDate(now),
		NotBefore: jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(expiry),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims)
	signed, err := token.SignedString(p.secret)
	if err != nil {
		return "", fmt.Errorf("failed to sign token: %w", err)
	}
	return signed, nil
}

func (p *JWTProvider) VerifyToken(tokenString string) (*JWTClaims, error) {
	claims := &JWTClaims{}
	token, err := jwt.ParseWithClaims(tokenString, claims,
		func(t *jwt.Token) (interface{}, error) {
			return p.secret, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(tokenIssuer),
		jwt.WithAudience(tokenAudience),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return nil, fmt.Errorf("invalid token: %w", err)
	}
	if !token.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}
