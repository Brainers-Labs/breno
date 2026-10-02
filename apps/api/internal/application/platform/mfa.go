package platform

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/google/uuid"
)

// MFAVerifier checks a user's TOTP or recovery code (workspacesecurity).
type MFAVerifier interface {
	CheckCode(ctx context.Context, userID uuid.UUID, code string) (bool, error)
}

// SetMFA enables two-factor password sign-in. Without it, an account that
// has MFA turned on can't sign in with a password at all (fail closed).
func (s *AuthService) SetMFA(v MFAVerifier) { s.mfa = v }

// Two-factor sign-in errors.
var (
	ErrMFAUnavailable = errors.New("two-factor sign-in isn't available on this server right now")
	ErrMFAChallenge   = errors.New("this sign-in attempt expired — enter your password again")
	ErrMFACode        = errors.New("that code didn't match")
)

const (
	mfaChallengeTTL     = 5 * time.Minute
	mfaChallengeTries   = 5
)

func hashChallenge(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *AuthService) startMFAChallenge(ctx context.Context, userID, orgID uuid.UUID, role, device, browser, os, ip, country string) (*LoginResult, error) {
	if s.mfa == nil {
		return nil, ErrMFAUnavailable
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	token := hex.EncodeToString(buf)
	_, err := s.pg.Pool.Exec(ctx, `INSERT INTO mfa_challenges (token_hash, user_id, org_id, role, device, browser, os, ip, country, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		hashChallenge(token), userID, orgID, role, device, browser, os, ip, country, time.Now().Add(mfaChallengeTTL))
	if err != nil {
		return nil, err
	}
	return &LoginResult{UserID: userID, OrgID: orgID, MFARequired: true, MFAToken: token}, nil
}

// VerifyMFA finishes a two-factor password sign-in: a valid code from the
// user's authenticator app (or a one-time recovery code) turns the
// challenge into a session. Each challenge allows a few attempts and lives
// five minutes.
func (s *AuthService) VerifyMFA(ctx context.Context, token, code string) (*LoginResult, error) {
	if s.mfa == nil {
		return nil, ErrMFAUnavailable
	}
	var id, userID, orgID uuid.UUID
	var role, device, browser, os, ip, country string
	err := s.pg.Pool.QueryRow(ctx, `UPDATE mfa_challenges SET attempts = attempts + 1
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > NOW() AND attempts < $2
		RETURNING id, user_id, org_id, role, device, browser, os, ip, country`, hashChallenge(token), mfaChallengeTries).
		Scan(&id, &userID, &orgID, &role, &device, &browser, &os, &ip, &country)
	if err != nil {
		return nil, ErrMFAChallenge
	}
	ok, err := s.mfa.CheckCode(ctx, userID, code)
	if err != nil {
		return nil, err
	}
	if !ok {
		s.logAuthEvent(ctx, userID, "", "Login Failure (MFA)", ip, device)
		return nil, ErrMFACode
	}
	tag, err := s.pg.Pool.Exec(ctx, `UPDATE mfa_challenges SET used_at = NOW() WHERE id = $1 AND used_at IS NULL`, id)
	if err != nil || tag.RowsAffected() != 1 {
		return nil, ErrMFAChallenge
	}
	res, err := s.issueSession(ctx, userID, orgID, role, device, browser, os, ip, country)
	if err != nil {
		return nil, err
	}
	s.logAuthEvent(ctx, userID, "", "Login Success (MFA)", ip, device)
	return res, nil
}
