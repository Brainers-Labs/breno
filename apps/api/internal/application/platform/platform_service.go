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
	pg          *postgres.Client
	jwt         *security.JWTProvider
	hasher      *security.PasswordHasher
	oidc        TokenVerifier
	oidcFront   *OIDCFrontChannel
	resetSender PasswordResetSender
	log         *slog.Logger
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

	accountType, plan := s.orgEdition(ctx, orgID)
	onboardingCompleted, cardTourCompleted := s.tourFlags(ctx, userID)

	return &LoginResult{
		AccessToken:         accessToken,
		RefreshToken:        refreshToken,
		UserID:              userID,
		OrgID:               orgID,
		Role:                role,
		AccountType:         accountType,
		Plan:                plan,
		OnboardingCompleted: onboardingCompleted,
		CardTourCompleted:   cardTourCompleted,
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

// orgEdition reads an org's edition and plan.
//
// Every session result must carry these: the web client turns account_type into
// the sirmx_edition cookie, and the middleware's edition gate is a no-op
// without it. A read failure falls back to the organization defaults rather
// than empty, so a session can never be issued with no edition at all.
func (s *AuthService) orgEdition(ctx context.Context, orgID uuid.UUID) (accountType, plan string) {
	if err := s.pg.Pool.QueryRow(ctx,
		`SELECT account_type, plan FROM organizations WHERE id = $1`, orgID).Scan(&accountType, &plan); err != nil {
		return "organization", "basic"
	}
	return accountType, plan
}

// LoginWithOIDC verifies an SSO ID token and issues a session for the
// matching provisioned user. Users are NOT auto-created here — they must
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

type LoginResult struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	UserID       uuid.UUID `json:"user_id"`
	OrgID        uuid.UUID `json:"org_id"`
	Role         string    `json:"role"`
	AccountType  string    `json:"account_type"`
	Plan         string    `json:"plan"`
	// OnboardingCompleted gates the post-registration feature tour — false
	// (including for a brand-new registration, where the column is unset)
	// means the frontend should show it.
	OnboardingCompleted bool `json:"onboarding_completed"`
	// CardTourCompleted gates the separate library-item (card detail page)
	// tour — independent of OnboardingCompleted, so finishing one never
	// skips the other.
	CardTourCompleted bool `json:"card_tour_completed"`
}

// ErrEmailTaken is returned by Register when the email already exists.
var ErrEmailTaken = errors.New("an account with this email already exists")

// Register performs self-serve tenant signup: it creates a new organization,
// the first user as its Admin (bcrypt-hashed password), the membership, and
// then issues a session — so the caller is logged in immediately. Email
// uniqueness is enforced by the users table; a collision maps to ErrEmailTaken.
func (s *AuthService) Register(ctx context.Context, email, name, password, orgName, accountType, plan, device, browser, os, ip, country string) (*LoginResult, error) {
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

	if accountType == "" {
		accountType = "organization"
	}
	if plan == "" {
		if accountType == "personal" {
			plan = "free"
		} else {
			plan = "basic"
		}
	}

	var orgID uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO organizations (name, account_type, plan) VALUES ($1, $2, $3) RETURNING id`, orgName, accountType, plan).Scan(&orgID); err != nil {
		return nil, fmt.Errorf("failed to create organization: %w", err)
	}

	var userID uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO users (email, name, password_hash, status)
		VALUES ($1, $2, $3, 'active')
		RETURNING id`, email, name, hash).Scan(&userID); err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	// First user of a self-serve org is its Admin.
	if _, err := tx.Exec(ctx, `
		INSERT INTO organization_members (org_id, user_id, role)
		VALUES ($1, $2, 'Admin')`, orgID, userID); err != nil {
		return nil, fmt.Errorf("failed to create membership: %w", err)
	}

	// Their only org starts active, so the switcher highlights it and login
	// resolves to it deterministically from the first session onward.
	if _, err := tx.Exec(ctx, `UPDATE users SET active_org_id = $1 WHERE id = $2`, orgID, userID); err != nil {
		return nil, fmt.Errorf("failed to set active org: %w", err)
	}

	// Grant the creator the Organization Owner RBAC role (migration 009/017).
	// Without this, user_roles is empty and loadPermissions returns nothing,
	// so every RequirePermission-gated route (providers, connectors, users,
	// governance) 403s — even for the org's own admin.
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_roles (user_id, role_id)
		VALUES ($1, '00000000-0000-0000-0000-000000000011')
		ON CONFLICT DO NOTHING`, userID); err != nil {
		return nil, fmt.Errorf("failed to assign owner role: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	res, err := s.issueSession(ctx, userID, orgID, "Admin", device, browser, os, ip, country)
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
	// org, falling back to the most recently joined — never an arbitrary row.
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

	// Issued through the shared path rather than a second copy of it: the
	// duplicate here silently omitted account_type and plan, so every password
	// login returned an empty edition and the client's edition gate never
	// engaged — while registration, which uses issueSession, worked.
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
	// cannot reuse issueSession — but it must still return the edition, or a
	// refresh would blank the client's sirmx_edition cookie and disable the
	// edition gate.
	accountType, plan := s.orgEdition(ctx, orgID)
	onboardingCompleted, cardTourCompleted := s.tourFlags(ctx, userID)

	return &LoginResult{
		AccessToken:         accessToken,
		RefreshToken:        newRefreshToken,
		UserID:              userID,
		OrgID:               orgID,
		Role:                role,
		AccountType:         accountType,
		Plan:                plan,
		OnboardingCompleted: onboardingCompleted,
		CardTourCompleted:   cardTourCompleted,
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
		// Unknown/inactive email — succeed silently (no enumeration).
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

func (s *AuthService) Logout(ctx context.Context, sessionID uuid.UUID) error {
	_, err := s.pg.Pool.Exec(ctx, "UPDATE sessions SET revoked_at = NOW() WHERE id = $1", sessionID)
	return err
}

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

type UserService struct {
	pg     *postgres.Client
	hasher *security.PasswordHasher
}

func NewUserService(pg *postgres.Client, hasher *security.PasswordHasher) *UserService {
	return &UserService{pg: pg, hasher: hasher}
}

type UserDTO struct {
	ID                  uuid.UUID  `json:"id"`
	Email               string     `json:"email"`
	Name                string     `json:"name"`
	Role                string     `json:"role"`
	Status              string     `json:"status"`
	LastLogin           *time.Time `json:"last_login,omitempty"`
	LoginCount          int        `json:"login_count"`
	AccountType         string     `json:"account_type"`
	Plan                string     `json:"plan"`
	OnboardingCompleted bool       `json:"onboarding_completed"`
	CardTourCompleted   bool       `json:"card_tour_completed"`
}

func (s *UserService) InviteUser(ctx context.Context, email, name, role string, orgID uuid.UUID, actorID uuid.UUID) (*UserDTO, error) {
	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var userID uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO users (email, name, password_hash, status, created_by)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id`,
		email, name, "", "active", actorID).Scan(&userID)
	if err != nil {
		return nil, err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO organization_members (org_id, user_id, role)
		VALUES ($1, $2, $3)`,
		orgID, userID, role)
	if err != nil {
		return nil, err
	}

	err = tx.Commit(ctx)
	if err != nil {
		return nil, err
	}

	return &UserDTO{
		ID:     userID,
		Email:  email,
		Name:   name,
		Role:   role,
		Status: "active",
	}, nil
}

func (s *UserService) ListUsers(ctx context.Context, orgID uuid.UUID) ([]*UserDTO, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT u.id, u.email, u.name, om.role, u.status, u.last_login, u.login_count
		FROM users u
		JOIN organization_members om ON om.user_id = u.id
		WHERE om.org_id = $1 AND u.deleted_at IS NULL AND om.deleted_at IS NULL`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := []*UserDTO{}
	for rows.Next() {
		var u UserDTO
		if err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.Status, &u.LastLogin, &u.LoginCount); err == nil {
			users = append(users, &u)
		}
	}
	return users, nil
}

func (s *UserService) UpdateRole(ctx context.Context, userID, orgID uuid.UUID, role string) error {
	_, err := s.pg.Pool.Exec(ctx, `
		UPDATE organization_members 
		SET role = $1, updated_at = NOW() 
		WHERE user_id = $2 AND org_id = $3`, role, userID, orgID)
	return err
}

func (s *UserService) DeleteUser(ctx context.Context, userID, orgID uuid.UUID, actorID uuid.UUID) error {
	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, "UPDATE users SET deleted_at = NOW(), deleted_by = $1 WHERE id = $2", actorID, userID)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, "UPDATE organization_members SET deleted_at = NOW(), deleted_by = $1 WHERE user_id = $2 AND org_id = $3", actorID, userID, orgID)
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// GetUser returns a single org-scoped user, or nil if not found.
func (s *UserService) GetUser(ctx context.Context, userID, orgID uuid.UUID) (*UserDTO, error) {
	var u UserDTO
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT u.id, u.email, u.name, om.role, u.status, u.last_login, u.login_count, o.account_type, o.plan,
		       u.onboarding_completed_at IS NOT NULL, u.card_tour_completed_at IS NOT NULL
		FROM users u
		JOIN organization_members om ON om.user_id = u.id
		JOIN organizations o ON o.id = om.org_id
		WHERE u.id = $1 AND om.org_id = $2 AND u.deleted_at IS NULL AND om.deleted_at IS NULL`,
		userID, orgID).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.Status, &u.LastLogin, &u.LoginCount, &u.AccountType, &u.Plan, &u.OnboardingCompleted, &u.CardTourCompleted)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// CompleteOnboarding marks the post-registration feature tour as seen, so it
// never shows again for this user (any device, any session) once dismissed
// or finished.
func (s *UserService) CompleteOnboarding(ctx context.Context, userID uuid.UUID) error {
	_, err := s.pg.Pool.Exec(ctx,
		`UPDATE users SET onboarding_completed_at = NOW() WHERE id = $1 AND onboarding_completed_at IS NULL`, userID)
	return err
}

// CompleteCardTour marks the separate library-item (card detail page) tour
// as seen — independent of CompleteOnboarding, so finishing one never marks
// the other done.
func (s *UserService) CompleteCardTour(ctx context.Context, userID uuid.UUID) error {
	_, err := s.pg.Pool.Exec(ctx,
		`UPDATE users SET card_tour_completed_at = NOW() WHERE id = $1 AND card_tour_completed_at IS NULL`, userID)
	return err
}

// UpdateProfile lets a user edit their own display name. Scoped to (user, org)
// so it can only touch the caller's own membership row.
func (s *UserService) UpdateProfile(ctx context.Context, userID, orgID uuid.UUID, name string) (*UserDTO, error) {
	_, err := s.pg.Pool.Exec(ctx, `
		UPDATE users SET name = $1, updated_at = NOW()
		WHERE id = $2 AND deleted_at IS NULL
		  AND EXISTS (SELECT 1 FROM organization_members om WHERE om.user_id = $2 AND om.org_id = $3 AND om.deleted_at IS NULL)`,
		name, userID, orgID)
	if err != nil {
		return nil, err
	}
	return s.GetUser(ctx, userID, orgID)
}

// GetUserByEmail resolves an org-scoped user by email (SCIM filter support).
func (s *UserService) GetUserByEmail(ctx context.Context, email string, orgID uuid.UUID) (*UserDTO, error) {
	var u UserDTO
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT u.id, u.email, u.name, om.role, u.status, u.last_login, u.login_count
		FROM users u
		JOIN organization_members om ON om.user_id = u.id
		WHERE lower(u.email) = lower($1) AND om.org_id = $2 AND u.deleted_at IS NULL AND om.deleted_at IS NULL`,
		email, orgID).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.Status, &u.LastLogin, &u.LoginCount)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// SetActive activates or deactivates a user (SCIM deprovisioning). Scoped to
// the org so an admin cannot toggle users outside their tenant.
func (s *UserService) SetActive(ctx context.Context, userID, orgID uuid.UUID, active bool) error {
	status := "disabled"
	if active {
		status = "active"
	}
	tag, err := s.pg.Pool.Exec(ctx, `
		UPDATE users SET status = $1, updated_at = NOW()
		WHERE id = $2 AND deleted_at IS NULL
		  AND EXISTS (SELECT 1 FROM organization_members om WHERE om.user_id = $2 AND om.org_id = $3 AND om.deleted_at IS NULL)`,
		status, userID, orgID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("user not found in organization")
	}
	return nil
}

type ProviderService struct {
	pg     *postgres.Client
	cipher *security.Cipher // encrypts provider API keys at rest; may be nil
}

func NewProviderService(pg *postgres.Client, cipher *security.Cipher) *ProviderService {
	return &ProviderService{pg: pg, cipher: cipher}
}

type ProviderDTO struct {
	ID                 uuid.UUID `json:"id"`
	ProviderName       string    `json:"provider_name"`
	Endpoint           string    `json:"endpoint"`
	ModelName          string    `json:"model_name"`
	EmbeddingModelName string    `json:"embedding_model_name"`
	Temperature        float64   `json:"temperature"`
	MaxTokens          int       `json:"max_tokens"`
	Enabled            bool      `json:"enabled"`
	Priority           int       `json:"priority"`
	IsDefault          bool      `json:"is_default"`
	APIKey             string    `json:"api_key,omitempty"` // write-only; blank on read
	APIKeySet          bool      `json:"api_key_set"`       // read: whether a key is stored
}

// AgentBinding maps an agent role to a provider (and optional model override).
type AgentBinding struct {
	AgentName     string `json:"agent_name"`
	ProviderName  string `json:"provider_name"`
	ModelOverride string `json:"model_override"`
}

func (s *ProviderService) ListProviders(ctx context.Context, orgID uuid.UUID) ([]*ProviderDTO, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT id, provider_name, COALESCE(endpoint,''), model_name, COALESCE(embedding_model_name,''),
		       temperature, max_tokens, enabled, priority, is_default,
		       (api_key_encrypted IS NOT NULL)
		FROM provider_settings
		WHERE org_id = $1 AND deleted_at IS NULL
		ORDER BY priority ASC`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	providers := []*ProviderDTO{}
	for rows.Next() {
		var p ProviderDTO
		if err := rows.Scan(&p.ID, &p.ProviderName, &p.Endpoint, &p.ModelName, &p.EmbeddingModelName,
			&p.Temperature, &p.MaxTokens, &p.Enabled, &p.Priority, &p.IsDefault, &p.APIKeySet); err == nil {
			p.APIKey = "" // never leak the key on read
			providers = append(providers, &p)
		}
	}
	return providers, nil
}

// UpsertProvider creates or updates a provider. A non-empty APIKey is encrypted
// and stored; a blank APIKey preserves the existing key (so metadata edits don't
// wipe the credential). Setting IsDefault demotes any other default first.
func (s *ProviderService) UpsertProvider(ctx context.Context, orgID uuid.UUID, dto *ProviderDTO) error {
	var encKey []byte
	if dto.APIKey != "" && s.cipher != nil {
		enc, err := s.cipher.EncryptString(dto.APIKey)
		if err != nil {
			return err
		}
		encKey = enc
	}

	if dto.IsDefault {
		if _, err := s.pg.Pool.Exec(ctx,
			`UPDATE provider_settings SET is_default = FALSE WHERE org_id=$1 AND provider_name <> $2`,
			orgID, dto.ProviderName); err != nil {
			return err
		}
	}

	// COALESCE keeps the stored key when encKey is nil (blank input).
	_, err := s.pg.Pool.Exec(ctx, `
		INSERT INTO provider_settings (org_id, provider_name, endpoint, model_name, embedding_model_name, temperature, max_tokens, enabled, priority, is_default, api_key_encrypted)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (org_id, provider_name) DO UPDATE SET
			endpoint = EXCLUDED.endpoint,
			model_name = EXCLUDED.model_name,
			embedding_model_name = EXCLUDED.embedding_model_name,
			temperature = EXCLUDED.temperature,
			max_tokens = EXCLUDED.max_tokens,
			enabled = EXCLUDED.enabled,
			priority = EXCLUDED.priority,
			is_default = EXCLUDED.is_default,
			api_key_encrypted = COALESCE(EXCLUDED.api_key_encrypted, provider_settings.api_key_encrypted),
			deleted_at = NULL,
			updated_at = NOW()`,
		orgID, dto.ProviderName, dto.Endpoint, dto.ModelName, dto.EmbeddingModelName,
		dto.Temperature, dto.MaxTokens, dto.Enabled, dto.Priority, dto.IsDefault, encKey)
	return err
}

// UpdateProvider is retained for the legacy admin handler (no key handling).
func (s *ProviderService) UpdateProvider(ctx context.Context, orgID uuid.UUID, dto *ProviderDTO) error {
	return s.UpsertProvider(ctx, orgID, dto)
}

// DeleteProvider soft-deletes a provider.
func (s *ProviderService) DeleteProvider(ctx context.Context, orgID uuid.UUID, name string) error {
	_, err := s.pg.Pool.Exec(ctx,
		`UPDATE provider_settings SET deleted_at = NOW(), is_default = FALSE WHERE org_id=$1 AND provider_name=$2`,
		orgID, name)
	return err
}

// ProviderKey returns the decrypted key for a provider (server-side only, e.g.
// for a live connection test). Never expose the result over the API.
func (s *ProviderService) ProviderKey(ctx context.Context, orgID uuid.UUID, name string) (endpoint, model, key string, err error) {
	var enc []byte
	err = s.pg.Pool.QueryRow(ctx,
		`SELECT COALESCE(endpoint,''), model_name, api_key_encrypted FROM provider_settings
		 WHERE org_id=$1 AND provider_name=$2 AND deleted_at IS NULL`, orgID, name).Scan(&endpoint, &model, &enc)
	if err != nil {
		return "", "", "", err
	}
	if len(enc) > 0 && s.cipher != nil {
		key, _ = s.cipher.DecryptString(enc)
	}
	return endpoint, model, key, nil
}

// ListBindings returns the per-agent provider bindings for an org.
func (s *ProviderService) ListBindings(ctx context.Context, orgID uuid.UUID) ([]*AgentBinding, error) {
	rows, err := s.pg.Pool.Query(ctx,
		`SELECT agent_name, provider_name, COALESCE(model_override,'') FROM agent_model_bindings WHERE org_id=$1 ORDER BY agent_name`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*AgentBinding{}
	for rows.Next() {
		var b AgentBinding
		if err := rows.Scan(&b.AgentName, &b.ProviderName, &b.ModelOverride); err == nil {
			out = append(out, &b)
		}
	}
	return out, nil
}

// SetBinding upserts (or clears, when ProviderName is blank) an agent binding.
func (s *ProviderService) SetBinding(ctx context.Context, orgID uuid.UUID, b *AgentBinding) error {
	if b.ProviderName == "" {
		_, err := s.pg.Pool.Exec(ctx, `DELETE FROM agent_model_bindings WHERE org_id=$1 AND agent_name=$2`, orgID, b.AgentName)
		return err
	}
	_, err := s.pg.Pool.Exec(ctx, `
		INSERT INTO agent_model_bindings (org_id, agent_name, provider_name, model_override)
		VALUES ($1, $2, $3, NULLIF($4,''))
		ON CONFLICT (org_id, agent_name) DO UPDATE SET
			provider_name = EXCLUDED.provider_name,
			model_override = EXCLUDED.model_override,
			updated_at = NOW()`,
		orgID, b.AgentName, b.ProviderName, b.ModelOverride)
	return err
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
// global/user layers) — the source of truth for editing a single section.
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
