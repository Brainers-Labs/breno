package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/security"
	"github.com/google/uuid"
)

type AuthService struct {
	pg                 *postgres.Client
	jwt                *security.JWTProvider
	hasher             *security.PasswordHasher
	oidc               TokenVerifier
	oidcFront          *OIDCFrontChannel
	googleAuth         *OIDCAuthenticator
	githubAuth         *GitHubAuthenticator
	resetSender        PasswordResetSender
	verificationSender VerificationSender
	welcomeSender      WelcomeSender
	billing            Billing
	mfa                MFAVerifier
	onLogout           func(ctx context.Context, userID uuid.UUID)
	log                *slog.Logger
}

func NewAuthService(pg *postgres.Client, jwt *security.JWTProvider, hasher *security.PasswordHasher) *AuthService {
	return &AuthService{pg: pg, jwt: jwt, hasher: hasher, log: slog.Default()}
}

// SetOIDCVerifier enables SSO login. When unset, LoginWithOIDC returns an
// error rather than accepting any token.
func (s *AuthService) SetOIDCVerifier(v TokenVerifier) {
	s.oidc = v
}

// SetOIDCFrontChannel publishes the IdP's public config so the login page
// can start the front-channel flow.
func (s *AuthService) SetOIDCFrontChannel(f OIDCFrontChannel) {
	s.oidcFront = &f
}

// OIDCFrontChannelConfig returns the public SSO config, or nil when SSO is
// not configured.
func (s *AuthService) OIDCFrontChannelConfig() *OIDCFrontChannel {
	return s.oidcFront
}

// VerificationSender delivers a one-click email-verification link. Mirrors
// PasswordResetSender: when unset (dev), Register logs the token instead.
type VerificationSender interface {
	SendVerification(ctx context.Context, email, name, rawToken string) error
}

// WelcomeSender delivers the post-verification welcome email.
type WelcomeSender interface {
	SendWelcome(ctx context.Context, email, name string) error
}

// Billing grants starter coins to a newly-created workspace (ADR-014).
// Narrow interface (satisfied structurally by *billing.Service) so this
// package takes no dependency on billing.
type Billing interface {
	Grant(ctx context.Context, orgID uuid.UUID, coins int64, idempotencyKey, reason string, grantedBy uuid.UUID) error
}

// starterCoins is every new workspace's free grant (product decision,
// 2026-09-29) â€” enough for roughly 100 free answers, or a couple of small
// agent runs, to try Breno for real before paying anything.
const starterCoins = 100

// SetBilling enables starter-coin grants on workspace creation â€” safe to
// never call (no starter coins, same as every other optional integration).
func (s *AuthService) SetBilling(b Billing) { s.billing = b }

// grantStarterCoins is best-effort and never blocks account creation on a
// billing hiccup â€” a missing welcome grant is a support ticket, not a
// reason to fail someone's signup. Idempotent by org ID, so it can never be
// double-granted even if this were ever called twice for the same org.
func (s *AuthService) grantStarterCoins(ctx context.Context, orgID, grantedBy uuid.UUID) {
	if s.billing == nil || starterCoins <= 0 {
		return
	}
	if err := s.billing.Grant(ctx, orgID, starterCoins, "starter_"+orgID.String(), "starter coins", grantedBy); err != nil {
		s.log.Warn("auth: failed to grant starter coins", "org_id", orgID, "error", err)
	}
}

// SetVerificationSender wires the delivery channel for verification links.
func (s *AuthService) SetVerificationSender(sender VerificationSender) { s.verificationSender = sender }

// SetWelcomeSender wires the delivery channel for the welcome email.
func (s *AuthService) SetWelcomeSender(sender WelcomeSender) { s.welcomeSender = sender }

// SetGoogleAuth enables self-serve "Continue with Google". Kept as a second,
// independent *OIDCAuthenticator instance (issuer hardcoded to Google) so
// this never touches the enterprise SSO config/behavior above.
func (s *AuthService) SetGoogleAuth(a *OIDCAuthenticator) { s.googleAuth = a }

// GoogleFrontChannelConfig returns Google's public OAuth config, or nil when
// GOOGLE_CLIENT_ID is not configured.
func (s *AuthService) GoogleFrontChannelConfig() *OIDCFrontChannel {
	if s.googleAuth == nil {
		return nil
	}
	front := s.googleAuth.FrontChannel()
	return &front
}

// SetGitHubAuth enables self-serve "Continue with GitHub".
func (s *AuthService) SetGitHubAuth(a *GitHubAuthenticator) { s.githubAuth = a }

// GitHubClientID returns the public GitHub OAuth App client ID, or "" when
// unconfigured.
func (s *AuthService) GitHubClientID() string {
	if s.githubAuth == nil {
		return ""
	}
	return s.githubAuth.clientID
}

// issueSession creates a session row and access/refresh tokens for an
// already-authenticated user. Shared by password and OIDC login so both
// paths mint identical sessions.
func (s *AuthService) issueSession(ctx context.Context, userID, orgID uuid.UUID, role, device, browser, os, ip, country string) (*LoginResult, error) {
	sessionID := uuid.New()
	refreshTokenBytes := sha256.Sum256([]byte(uuid.New().String() + time.Now().String()))
	refreshToken := hex.EncodeToString(refreshTokenBytes[:])

	expiresAt := time.Now().Add(7 * 24 * time.Hour)
	_, err := s.pg.Pool.Exec(ctx, `
		INSERT INTO sessions (id, user_id, refresh_token, device_name, browser, operating_system, ip_address, country, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		sessionID, userID, refreshToken, device, browser, os, ip, country, expiresAt)
	if err != nil {
		return nil, fmt.Errorf("failed to save session: %w", err)
	}

	accessToken, err := s.jwt.GenerateToken(security.JWTClaims{
		UserID:         userID,
		OrganizationID: orgID,
		SessionID:      sessionID,
		Role:           role,
		ExpiresAt:      time.Now().Add(15 * time.Minute).Unix(),
	})
	if err != nil {
		return nil, err
	}

	_, _ = s.pg.Pool.Exec(ctx, "UPDATE users SET last_login = NOW(), login_count = login_count + 1 WHERE id = $1", userID)

	plan := s.orgPlan(ctx, orgID)
	onboardingCompleted, cardTourCompleted := s.tourFlags(ctx, userID)

	return &LoginResult{
		AccessToken:         accessToken,
		RefreshToken:        refreshToken,
		UserID:              userID,
		OrgID:               orgID,
		Role:                role,
		Plan:                plan,
		OnboardingCompleted: onboardingCompleted,
		CardTourCompleted:   cardTourCompleted,
		EmailVerified:       s.emailVerified(ctx, userID),
	}, nil
}

// tourFlags reports whether this user has ever finished each of the two
// independent onboarding tours (the post-registration dashboard tour, and
// the separate library-item/card detail tour). A read failure defaults both
// to "completed" (fail open, same direction as every other permissive
// default in this service) so a transient DB hiccup can never re-trap an
// existing user in either tour on every login.
func (s *AuthService) tourFlags(ctx context.Context, userID uuid.UUID) (onboarding bool, cardTour bool) {
	if err := s.pg.Pool.QueryRow(ctx,
		`SELECT onboarding_completed_at IS NOT NULL, card_tour_completed_at IS NOT NULL FROM users WHERE id = $1`,
		userID).Scan(&onboarding, &cardTour); err != nil {
		return true, true
	}
	return onboarding, cardTour
}

// emailVerified reports whether the user has completed email verification.
// A read failure defaults to true (fail open, same direction as tourFlags) so
// a transient DB hiccup can never wrongly nag an already-verified user.
func (s *AuthService) emailVerified(ctx context.Context, userID uuid.UUID) bool {
	var verified bool
	if err := s.pg.Pool.QueryRow(ctx,
		`SELECT email_verified_at IS NOT NULL FROM users WHERE id = $1`, userID).Scan(&verified); err != nil {
		return true
	}
	return verified
}

// orgPlan reads a workspace's plan on the solo â†’ team â†’ organization â†’
// enterprise ladder. A read failure reports Solo â€” the least entitled plan.
func (s *AuthService) orgPlan(ctx context.Context, orgID uuid.UUID) string {
	var plan string
	if err := s.pg.Pool.QueryRow(ctx,
		`SELECT plan FROM organizations WHERE id = $1`, orgID).Scan(&plan); err != nil {
		return PlanSolo
	}
	return plan
}

// LoginWithOIDC verifies an SSO ID token and issues a session for the
// matching provisioned user. Users are NOT auto-created here â€” they must
// exist (via SCIM provisioning or invite), so SSO cannot mint accounts in
// arbitrary orgs.
func (s *AuthService) LoginWithOIDC(ctx context.Context, rawIDToken, device, browser, osName, ip, country string) (*LoginResult, error) {
	if s.oidc == nil {
		return nil, errors.New("SSO is not configured")
	}
	claims, err := s.oidc.Verify(ctx, rawIDToken)
	if err != nil {
		s.logAuthEvent(ctx, uuid.Nil, "", "SSO Failure (Token)", ip, device)
		return nil, errors.New("invalid SSO token")
	}

	var userID, orgID uuid.UUID
	var status, role string
	err = s.pg.Pool.QueryRow(ctx, `
		SELECT u.id, u.status, om.org_id, om.role
		FROM users u
		JOIN organization_members om ON om.user_id = u.id
		WHERE u.email = $1 AND u.deleted_at IS NULL AND om.deleted_at IS NULL`, claims.Email).Scan(&userID, &status, &orgID, &role)
	if err != nil {
		s.logAuthEvent(ctx, uuid.Nil, claims.Email, "SSO Failure (No User)", ip, device)
		return nil, errors.New("no account is provisioned for this identity")
	}
	if status != "active" {
		s.logAuthEvent(ctx, userID, claims.Email, "SSO Failure (Disabled)", ip, device)
		return nil, errors.New("account disabled")
	}

	res, err := s.issueSession(ctx, userID, orgID, role, device, browser, osName, ip, country)
	if err != nil {
		return nil, err
	}
	s.logAuthEvent(ctx, userID, claims.Email, "SSO Login Success", ip, device)
	return res, nil
}

// LoginOrRegisterWithGoogle verifies a Google ID token (the frontend runs the
// exact same implicit id_token flow as enterprise SSO) and, unlike
// LoginWithOIDC, auto-provisions a personal account on a first-time identity
// rather than rejecting it â€” this is the self-serve "Continue with Google"
// entry point, deliberately independent of the admin-provisioned enterprise
// SSO rule above.
func (s *AuthService) LoginOrRegisterWithGoogle(ctx context.Context, rawIDToken, device, browser, osName, ip, country string) (*LoginResult, error) {
	if s.googleAuth == nil {
		return nil, errors.New("Google login is not configured")
	}
	claims, err := s.googleAuth.Verify(ctx, rawIDToken)
	if err != nil {
		s.logAuthEvent(ctx, uuid.Nil, "", "Google Login Failure (Token)", ip, device)
		return nil, errors.New("invalid Google token")
	}

	userID, orgID, role, err := s.resolveOrCreateGoogleUser(ctx, claims.Subject, claims.Email, claims.Name)
	if err != nil {
		return nil, err
	}

	res, err := s.issueSession(ctx, userID, orgID, role, device, browser, osName, ip, country)
	if err != nil {
		return nil, err
	}
	s.logAuthEvent(ctx, userID, claims.Email, "Google Login Success", ip, device)
	return res, nil
}

// LoginOrRegisterWithGitHub exchanges a GitHub OAuth authorization code
// (server-side â€” GitHub has no OIDC/id_token flow, only classic
// code-for-token) and auto-provisions a personal account on a first-time
// identity, same rule as Google.
func (s *AuthService) LoginOrRegisterWithGitHub(ctx context.Context, code, device, browser, osName, ip, country string) (*LoginResult, error) {
	if s.githubAuth == nil {
		return nil, errors.New("GitHub login is not configured")
	}
	identity, err := s.githubAuth.Exchange(ctx, code)
	if err != nil {
		s.logAuthEvent(ctx, uuid.Nil, "", "GitHub Login Failure (Token)", ip, device)
		return nil, errors.New("invalid GitHub authorization code")
	}

	userID, orgID, role, err := s.resolveOrCreateGitHubUser(ctx, identity.ID, identity.Email, identity.Name)
	if err != nil {
		return nil, err
	}

	res, err := s.issueSession(ctx, userID, orgID, role, device, browser, osName, ip, country)
	if err != nil {
		return nil, err
	}
	s.logAuthEvent(ctx, userID, identity.Email, "GitHub Login Success", ip, device)
	return res, nil
}

// resolveOrCreateGoogleUser matches an existing user by google_sub or,
// failing that, by a verified email already on file (so a password-based
// account naturally links rather than duplicating), and auto-provisions a
// new personal account otherwise. google_sub is (re)linked on every call so
// the next sign-in resolves directly without depending on email at all.
func (s *AuthService) resolveOrCreateGoogleUser(ctx context.Context, sub, email, name string) (userID, orgID uuid.UUID, role string, err error) {
	err = s.pg.Pool.QueryRow(ctx, `
		SELECT u.id, om.org_id, om.role
		FROM users u
		JOIN organization_members om ON om.user_id = u.id
		WHERE (u.google_sub = $1 OR (u.email = $2 AND u.email_verified_at IS NOT NULL))
		  AND u.deleted_at IS NULL AND om.deleted_at IS NULL
		ORDER BY (om.org_id = u.active_org_id) DESC, om.created_at DESC
		LIMIT 1`, sub, email).Scan(&userID, &orgID, &role)
	if err != nil {
		if userID, orgID, err = s.createOAuthAccount(ctx, email, name); err != nil {
			return uuid.Nil, uuid.Nil, "", err
		}
		role = RoleOwner
	}

	if _, linkErr := s.pg.Pool.Exec(ctx, `UPDATE users SET google_sub = $1 WHERE id = $2 AND google_sub IS NULL`, sub, userID); linkErr != nil && s.log != nil {
		s.log.Warn("failed to link google_sub", "error", linkErr, "user_id", userID)
	}
	return userID, orgID, role, nil
}

// resolveOrCreateGitHubUser mirrors resolveOrCreateGoogleUser for the
// github_id identity column.
func (s *AuthService) resolveOrCreateGitHubUser(ctx context.Context, githubID int64, email, name string) (userID, orgID uuid.UUID, role string, err error) {
	err = s.pg.Pool.QueryRow(ctx, `
		SELECT u.id, om.org_id, om.role
		FROM users u
		JOIN organization_members om ON om.user_id = u.id
		WHERE (u.github_id = $1 OR (u.email = $2 AND u.email_verified_at IS NOT NULL))
		  AND u.deleted_at IS NULL AND om.deleted_at IS NULL
		ORDER BY (om.org_id = u.active_org_id) DESC, om.created_at DESC
		LIMIT 1`, githubID, email).Scan(&userID, &orgID, &role)
	if err != nil {
		if userID, orgID, err = s.createOAuthAccount(ctx, email, name); err != nil {
			return uuid.Nil, uuid.Nil, "", err
		}
		role = RoleOwner
	}

	if _, linkErr := s.pg.Pool.Exec(ctx, `UPDATE users SET github_id = $1 WHERE id = $2 AND github_id IS NULL`, githubID, userID); linkErr != nil && s.log != nil {
		s.log.Warn("failed to link github_id", "error", linkErr, "user_id", userID)
	}
	return userID, orgID, role, nil
}

type LoginResult struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	UserID       uuid.UUID `json:"user_id"`
	OrgID        uuid.UUID `json:"org_id"`
	// Role is the caller's role in this workspace: owner|admin|member|viewer.
	Role string `json:"role"`
	// Plan is the workspace's plan: solo|team|organization|enterprise.
	Plan string `json:"plan"`
	// OnboardingCompleted gates the post-registration feature tour â€” false
	// (including for a brand-new registration, where the column is unset)
	// means the frontend should show it.
	OnboardingCompleted bool `json:"onboarding_completed"`
	// CardTourCompleted gates the separate library-item (card detail page)
	// tour â€” independent of OnboardingCompleted, so finishing one never
	// skips the other.
	CardTourCompleted bool `json:"card_tour_completed"`
	// DemoSandbox is true for a session opened by a sandbox demo link: the
	// workspace is a disposable copy that is erased on logout. The client
	// shows a notice from this, never from a guess.
	DemoSandbox bool `json:"demo_sandbox,omitempty"`
	// EmailVerified drives the frontend's persistent reminder banner. True
	// immediately for Google/GitHub-provisioned accounts (the IdP already
	// verified the address).
	EmailVerified bool `json:"email_verified"`
	// MFARequired: the password was right but the account uses two-factor
	// sign-in â€” no session yet; finish with VerifyMFA(MFAToken, code).
	MFARequired bool   `json:"mfa_required,omitempty"`
	MFAToken    string `json:"mfa_token,omitempty"`
}

// ErrEmailTaken is returned by Register when the email already exists.
var ErrEmailTaken = errors.New("an account with this email already exists")

// Register performs self-serve signup: it creates the user, their first
// workspace (they are its owner) and issues a session â€” so the caller is
// logged in immediately. Every workspace is the same product; it starts on
// the Solo plan unless another plan on the ladder is requested. Email
// uniqueness is enforced by the users table; a collision maps to ErrEmailTaken.
func (s *AuthService) Register(ctx context.Context, email, name, password, workspaceName, plan, device, browser, os, ip, country string) (*LoginResult, error) {
	plan, err := NormalizePlan(plan)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(workspaceName) == "" {
		workspaceName = defaultWorkspaceName(name, email)
	}
	hash, err := s.hasher.HashPassword(password)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}

	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// Reject a duplicate email before creating an org we'd have to roll back.
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE email = $1 AND deleted_at IS NULL)`, email).Scan(&exists); err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrEmailTaken
	}

	var orgID uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO organizations (name, plan) VALUES ($1, $2) RETURNING id`, workspaceName, plan).Scan(&orgID); err != nil {
		return nil, fmt.Errorf("failed to create workspace: %w", err)
	}

	var userID uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO users (email, name, password_hash, status)
		VALUES ($1, $2, $3, 'active')
		RETURNING id`, email, name, hash).Scan(&userID); err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	if _, err := tx.Exec(ctx, `UPDATE organizations SET created_by = $1 WHERE id = $2`, userID, orgID); err != nil {
		return nil, fmt.Errorf("failed to record workspace creator: %w", err)
	}
	// The person who creates a workspace owns it.
	if _, err := tx.Exec(ctx, `
		INSERT INTO organization_members (org_id, user_id, role)
		VALUES ($1, $2, 'owner')`, orgID, userID); err != nil {
		return nil, fmt.Errorf("failed to create membership: %w", err)
	}

	// Their only org starts active, so the switcher highlights it and login
	// resolves to it deterministically from the first session onward.
	if _, err := tx.Exec(ctx, `UPDATE users SET active_org_id = $1 WHERE id = $2`, orgID, userID); err != nil {
		return nil, fmt.Errorf("failed to set active org: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	s.grantStarterCoins(ctx, orgID, userID)

	// Best-effort: a delivery failure must never block registration itself â€”
	// the user is already created and logged in either way (soft reminder
	// banner covers the unverified state, not a hard gate).
	if err := s.issueVerificationToken(ctx, userID, email, name); err != nil && s.log != nil {
		s.log.Error("failed to issue verification email", "error", err, "user_id", userID)
	}

	res, err := s.issueSession(ctx, userID, orgID, RoleOwner, device, browser, os, ip, country)
	if err != nil {
		return nil, err
	}
	s.logAuthEvent(ctx, userID, email, "Registration Success", ip, device)
	return res, nil
}

func (s *AuthService) Login(ctx context.Context, email, password, device, browser, os, ip, country string) (*LoginResult, error) {
	var userID, orgID uuid.UUID
	var passwordHash, status, role string

	// A user can belong to many orgs. Resolve the session to their chosen active
	// org, falling back to the most recently joined â€” never an arbitrary row.
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT u.id, u.password_hash, u.status, om.org_id, om.role
		FROM users u
		JOIN organization_members om ON om.user_id = u.id
		WHERE u.email = $1 AND u.deleted_at IS NULL AND om.deleted_at IS NULL
		ORDER BY (om.org_id = u.active_org_id) DESC, om.created_at DESC
		LIMIT 1`, email).Scan(&userID, &passwordHash, &status, &orgID, &role)
	if err != nil {
		s.logAuthEvent(ctx, uuid.Nil, email, "Login Failure", ip, device)
		return nil, errors.New("invalid credentials")
	}

	if status != "active" {
		s.logAuthEvent(ctx, userID, email, "Login Failure (Disabled)", ip, device)
		return nil, errors.New("account disabled")
	}

	if !s.hasher.CheckPasswordHash(password, passwordHash) {
		s.logAuthEvent(ctx, userID, email, "Login Failure (Password)", ip, device)
		return nil, errors.New("invalid credentials")
	}

	// Two-factor accounts stop here: a short-lived challenge stands in for
	// the session until VerifyMFA checks the code.
	var mfaOn bool
	if err := s.pg.Pool.QueryRow(ctx, `SELECT mfa_enabled_at IS NOT NULL FROM users WHERE id = $1`, userID).Scan(&mfaOn); err != nil {
		return nil, err
	}
	if mfaOn {
		return s.startMFAChallenge(ctx, userID, orgID, role, device, browser, os, ip, country)
	}

	// Issued through the shared path rather than a second copy of it: the
	// duplicate here silently omitted account_type and plan, so every password
	// login returned an empty edition and the client's edition gate never
	// engaged â€” while registration, which uses issueSession, worked.
	res, err := s.issueSession(ctx, userID, orgID, role, device, browser, os, ip, country)
	if err != nil {
		return nil, err
	}

	s.logAuthEvent(ctx, userID, email, "Login Success", ip, device)

	return res, nil
}

func (s *AuthService) Refresh(ctx context.Context, refreshToken, device, browser, os, ip, country string) (*LoginResult, error) {
	var sessionID, userID, orgID uuid.UUID
	var role, email string
	var expiresAt time.Time
	var revokedAt *time.Time

	// Resolve to the user's active org (fall back to most recent), matching Login,
	// so a refresh keeps the session on whatever org the user last switched to.
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT s.id, s.user_id, s.expires_at, s.revoked_at, om.org_id, om.role, u.email
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		JOIN organization_members om ON om.user_id = u.id
		WHERE s.refresh_token = $1 AND u.deleted_at IS NULL AND om.deleted_at IS NULL
		ORDER BY (om.org_id = u.active_org_id) DESC, om.created_at DESC
		LIMIT 1`,
		refreshToken).Scan(&sessionID, &userID, &expiresAt, &revokedAt, &orgID, &role, &email)
	if err != nil {
		return nil, errors.New("invalid refresh token")
	}

	if revokedAt != nil || time.Now().After(expiresAt) {
		return nil, errors.New("refresh token expired or revoked")
	}

	newSessionID := uuid.New()
	newRefreshTokenBytes := sha256.Sum256([]byte(uuid.New().String() + time.Now().String()))
	newRefreshToken := hex.EncodeToString(newRefreshTokenBytes[:])

	_, _ = s.pg.Pool.Exec(ctx, "UPDATE sessions SET revoked_at = NOW() WHERE id = $1", sessionID)

	newExpiresAt := time.Now().Add(7 * 24 * time.Hour)
	_, err = s.pg.Pool.Exec(ctx, `
		INSERT INTO sessions (id, user_id, refresh_token, device_name, browser, operating_system, ip_address, country, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		newSessionID, userID, newRefreshToken, device, browser, os, ip, country, newExpiresAt)
	if err != nil {
		return nil, err
	}

	claims := security.JWTClaims{
		UserID:         userID,
		OrganizationID: orgID,
		SessionID:      newSessionID,
		Role:           role,
		ExpiresAt:      time.Now().Add(15 * time.Minute).Unix(),
	}
	accessToken, err := s.jwt.GenerateToken(claims)
	if err != nil {
		return nil, err
	}

	s.logAuthEvent(ctx, userID, email, "Refresh Success", ip, device)

	// Refresh rotates an existing session rather than issuing a new one, so it
	// cannot reuse issueSession â€” but it must still return the plan.
	plan := s.orgPlan(ctx, orgID)
	onboardingCompleted, cardTourCompleted := s.tourFlags(ctx, userID)

	return &LoginResult{
		AccessToken:         accessToken,
		RefreshToken:        newRefreshToken,
		UserID:              userID,
		OrgID:               orgID,
		Role:                role,
		Plan:                plan,
		OnboardingCompleted: onboardingCompleted,
		CardTourCompleted:   cardTourCompleted,
		EmailVerified:       s.emailVerified(ctx, userID),
	}, nil
}

// PasswordResetSender delivers a reset token to a user (email, etc.). Kept as
// an interface so the auth service does not depend on an email provider; when
// none is wired, RequestPasswordReset logs the token (dev) instead of sending.
type PasswordResetSender interface {
	SendPasswordReset(ctx context.Context, email, rawToken string) error
}

// SetPasswordResetSender wires the delivery channel for reset tokens.
func (s *AuthService) SetPasswordResetSender(sender PasswordResetSender) { s.resetSender = sender }

const passwordResetTTL = time.Hour

// RequestPasswordReset issues a single-use reset token for the account with the
// given email and hands it to the configured sender. To avoid user
// enumeration it returns nil whether or not the email exists; only a hash of
// the token is stored.
func (s *AuthService) RequestPasswordReset(ctx context.Context, email, ip, device string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	var userID uuid.UUID
	err := s.pg.Pool.QueryRow(ctx, `SELECT id FROM users WHERE email = $1 AND deleted_at IS NULL AND status = 'active'`, email).Scan(&userID)
	if err != nil {
		// Unknown/inactive email â€” succeed silently (no enumeration).
		return nil
	}

	rawToken := uuid.NewString() + uuid.NewString()
	sum := sha256.Sum256([]byte(rawToken))
	tokenHash := hex.EncodeToString(sum[:])

	if _, err := s.pg.Pool.Exec(ctx, `
		INSERT INTO password_reset_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)`, userID, tokenHash, time.Now().Add(passwordResetTTL)); err != nil {
		return fmt.Errorf("failed to store reset token: %w", err)
	}

	s.logAuthEvent(ctx, userID, email, "Password Reset Requested", ip, device)

	if s.resetSender != nil {
		return s.resetSender.SendPasswordReset(ctx, email, rawToken)
	}
	// No sender configured (dev): surface the token in logs so the flow is
	// exercisable without an email provider. Never do this in production.
	if s.log != nil {
		s.log.Warn("password reset token issued but no sender configured; logging token for dev only",
			"email", email, "reset_token", rawToken)
	}
	return nil
}

// ErrInvalidResetToken is returned when a reset token is unknown, expired, or
// already used.
var ErrInvalidResetToken = errors.New("invalid or expired reset token")

// ResetPassword consumes a reset token and sets a new bcrypt password. The
// token is single-use; all of the user's sessions are revoked on success.
func (s *AuthService) ResetPassword(ctx context.Context, rawToken, newPassword string) error {
	sum := sha256.Sum256([]byte(rawToken))
	tokenHash := hex.EncodeToString(sum[:])

	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var id, userID uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT id, user_id FROM password_reset_tokens
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > NOW()`, tokenHash).Scan(&id, &userID)
	if err != nil {
		return ErrInvalidResetToken
	}

	hash, err := s.hasher.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}

	if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $1, updated_at = NOW() WHERE id = $2`, hash, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE password_reset_tokens SET used_at = NOW() WHERE id = $1`, id); err != nil {
		return err
	}
	// Revoke existing sessions so a leaked session can't survive a reset.
	if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`, userID); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

const verificationTTL = 24 * time.Hour

// issueVerificationToken generates and stores a single-use verification
// token and hands it to the configured sender. Mirrors
// RequestPasswordReset's token handling exactly.
func (s *AuthService) issueVerificationToken(ctx context.Context, userID uuid.UUID, email, name string) error {
	rawToken := uuid.NewString() + uuid.NewString()
	sum := sha256.Sum256([]byte(rawToken))
	tokenHash := hex.EncodeToString(sum[:])

	if _, err := s.pg.Pool.Exec(ctx, `
		INSERT INTO email_verification_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)`, userID, tokenHash, time.Now().Add(verificationTTL)); err != nil {
		return fmt.Errorf("failed to store verification token: %w", err)
	}

	if s.verificationSender != nil {
		return s.verificationSender.SendVerification(ctx, email, name, rawToken)
	}
	// No sender configured (dev): surface the token in logs so the flow is
	// exercisable without an email provider. Never do this in production.
	if s.log != nil {
		s.log.Warn("verification token issued but no sender configured; logging token for dev only",
			"email", email, "verification_token", rawToken)
	}
	return nil
}

// ErrInvalidVerificationToken is returned when a verification token is
// unknown, expired, or already used.
var ErrInvalidVerificationToken = errors.New("invalid or expired verification token")

// VerifyEmail consumes a one-click verification token. It is deliberately
// public/tokenless-auth (the token itself is the credential, same shape as
// ResetPassword) so the link works even when opened on a device with no
// active session. Fires the welcome email on the first successful
// verification only.
func (s *AuthService) VerifyEmail(ctx context.Context, rawToken string) error {
	sum := sha256.Sum256([]byte(rawToken))
	tokenHash := hex.EncodeToString(sum[:])

	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var id, userID uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT id, user_id FROM email_verification_tokens
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > NOW()`, tokenHash).Scan(&id, &userID)
	if err != nil {
		return ErrInvalidVerificationToken
	}

	var alreadyVerified bool
	var email, name string
	if err := tx.QueryRow(ctx,
		`SELECT email_verified_at IS NOT NULL, email, name FROM users WHERE id = $1`,
		userID).Scan(&alreadyVerified, &email, &name); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `UPDATE users SET email_verified_at = NOW() WHERE id = $1 AND email_verified_at IS NULL`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE email_verification_tokens SET used_at = NOW() WHERE id = $1`, id); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	if !alreadyVerified {
		if s.welcomeSender != nil {
			if err := s.welcomeSender.SendWelcome(ctx, email, name); err != nil && s.log != nil {
				s.log.Error("failed to send welcome email", "error", err, "user_id", userID)
			}
		} else if s.log != nil {
			s.log.Info("welcome email would be sent (no sender configured)", "email", email)
		}
	}
	return nil
}

// ResendVerification re-issues a verification token for an already
// logged-in but unverified user. Idempotent no-op for an already-verified
// account rather than an error, so a stale "resend" click never surfaces a
// confusing failure.
func (s *AuthService) ResendVerification(ctx context.Context, userID uuid.UUID) error {
	var email, name string
	var verified bool
	if err := s.pg.Pool.QueryRow(ctx,
		`SELECT email, name, email_verified_at IS NOT NULL FROM users WHERE id = $1`,
		userID).Scan(&email, &name, &verified); err != nil {
		return errors.New("user not found")
	}
	if verified {
		return nil
	}
	return s.issueVerificationToken(ctx, userID, email, name)
}

// createOAuthAccount provisions a brand-new user and their first (Solo)
// workspace for a first-time Google/GitHub sign-in, mirroring Register's transaction
// but with no password (OAuth-only login) and email_verified_at set
// immediately, since the identity provider has already verified the
// address â€” no verification email is sent for these accounts.
func (s *AuthService) createOAuthAccount(ctx context.Context, email, name string) (userID, orgID uuid.UUID, err error) {
	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	defer tx.Rollback(ctx)

	if err := tx.QueryRow(ctx,
		`INSERT INTO organizations (name, plan) VALUES ($1, $2) RETURNING id`,
		defaultWorkspaceName(name, email), PlanSolo).Scan(&orgID); err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("failed to create workspace: %w", err)
	}

	if err := tx.QueryRow(ctx, `
		INSERT INTO users (email, name, status, email_verified_at)
		VALUES ($1, $2, 'active', NOW())
		RETURNING id`, email, name).Scan(&userID); err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("failed to create user: %w", err)
	}

	if _, err := tx.Exec(ctx, `UPDATE organizations SET created_by = $1 WHERE id = $2`, userID, orgID); err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("failed to record workspace creator: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO organization_members (org_id, user_id, role)
		VALUES ($1, $2, 'owner')`, orgID, userID); err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("failed to create membership: %w", err)
	}

	if _, err := tx.Exec(ctx, `UPDATE users SET active_org_id = $1 WHERE id = $2`, orgID, userID); err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("failed to set active org: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	s.grantStarterCoins(ctx, orgID, userID)
	return userID, orgID, nil
}

func (s *AuthService) Logout(ctx context.Context, sessionID uuid.UUID) error {
	var userID uuid.UUID
	_ = s.pg.Pool.QueryRow(ctx, "SELECT user_id FROM sessions WHERE id = $1", sessionID).Scan(&userID)
	_, err := s.pg.Pool.Exec(ctx, "UPDATE sessions SET revoked_at = NOW() WHERE id = $1", sessionID)
	if err == nil && userID != uuid.Nil && s.onLogout != nil {
		s.onLogout(ctx, userID)
	}
	return err
}

// SetLogoutHook registers what runs after a session is signed out, with the
// user it belonged to. Demo sandboxes use it to erase themselves.
func (s *AuthService) SetLogoutHook(f func(ctx context.Context, userID uuid.UUID)) { s.onLogout = f }

func (s *AuthService) logAuthEvent(ctx context.Context, userID uuid.UUID, email, eventType, ip, userAgent string) {
	if s.pg == nil || s.pg.Pool == nil {
		return
	}
	var uid interface{} = nil
	if userID != uuid.Nil {
		uid = userID
	}
	_, _ = s.pg.Pool.Exec(ctx, `
		INSERT INTO authentication_events (user_id, email, event_type, ip_address, user_agent)
		VALUES ($1, $2, $3, $4, $5)`,
		uid, email, eventType, ip, userAgent)
}

type SettingsService struct {
	pg *postgres.Client
}

func NewSettingsService(pg *postgres.Client) *SettingsService {
	return &SettingsService{pg: pg}
}

func (s *SettingsService) GetMergedSettings(ctx context.Context, orgID, userID uuid.UUID) (map[string]interface{}, error) {
	merged := make(map[string]interface{})

	// 1. Load global settings
	var globalStr string
	_ = s.pg.Pool.QueryRow(ctx, "SELECT value FROM system_configuration WHERE key = 'global_settings'").Scan(&globalStr)
	if globalStr != "" {
		_ = json.Unmarshal([]byte(globalStr), &merged)
	}

	// 2. Load organization settings
	var orgStr string
	_ = s.pg.Pool.QueryRow(ctx, "SELECT settings::text FROM organization_settings WHERE org_id = $1", orgID).Scan(&orgStr)
	if orgStr != "" {
		var orgSettings map[string]interface{}
		if err := json.Unmarshal([]byte(orgStr), &orgSettings); err == nil {
			for k, v := range orgSettings {
				merged[k] = v
			}
		}
	}

	// 3. Load user settings
	var userStr string
	_ = s.pg.Pool.QueryRow(ctx, "SELECT settings::text FROM user_settings WHERE user_id = $1", userID).Scan(&userStr)
	if userStr != "" {
		var userSettings map[string]interface{}
		if err := json.Unmarshal([]byte(userStr), &userSettings); err == nil {
			for k, v := range userSettings {
				merged[k] = v
			}
		}
	}

	return merged, nil
}

// GetOrgSettings returns the organization's own settings blob (not merged with
// global/user layers) â€” the source of truth for editing a single section.
func (s *SettingsService) GetOrgSettings(ctx context.Context, orgID uuid.UUID) (map[string]interface{}, error) {
	out := make(map[string]interface{})
	var raw string
	_ = s.pg.Pool.QueryRow(ctx, "SELECT settings::text FROM organization_settings WHERE org_id = $1", orgID).Scan(&raw)
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	return out, nil
}

// UpdateOrgSettings MERGES the patch into the org's existing settings (top-level
// keys), so each settings section (profile, security, ai, notifications) can be
// saved independently without wiping the others. A full replace would drop
// every section not present in the request.
func (s *SettingsService) UpdateOrgSettings(ctx context.Context, orgID uuid.UUID, patch map[string]interface{}) error {
	current, err := s.GetOrgSettings(ctx, orgID)
	if err != nil {
		return err
	}
	for k, v := range patch {
		current[k] = v
	}
	settingsJSON, err := json.Marshal(current)
	if err != nil {
		return err
	}
	_, err = s.pg.Pool.Exec(ctx, `
		INSERT INTO organization_settings (org_id, settings)
		VALUES ($1, $2)
		ON CONFLICT (org_id) DO UPDATE SET settings = EXCLUDED.settings, updated_at = NOW()`,
		orgID, settingsJSON)
	return err
}

// UpdateOrgName updates the canonical organization display name (the
// organizations.name column), kept in sync when the profile section is saved.
func (s *SettingsService) UpdateOrgName(ctx context.Context, orgID uuid.UUID, name string) error {
	_, err := s.pg.Pool.Exec(ctx, "UPDATE organizations SET name = $2 WHERE id = $1", orgID, name)
	return err
}
