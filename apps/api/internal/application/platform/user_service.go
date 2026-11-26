package platform

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/security"
	"github.com/google/uuid"
)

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
	Plan                string     `json:"plan"`
	OnboardingCompleted bool       `json:"onboarding_completed"`
	CardTourCompleted   bool       `json:"card_tour_completed"`
	EmailVerified       bool       `json:"email_verified"`
}

func (s *UserService) InviteUser(ctx context.Context, email, name, role string, orgID uuid.UUID, actorID uuid.UUID) (*UserDTO, error) {
	if role == "" {
		role = RoleMember
	}
	if !InvitableRole(role) {
		return nil, ErrInvalidRole
	}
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

// UpdateRole changes a member's role in orgID. Ownership never changes here â€”
// see TransferOwnership â€” so the owner's role can't be changed and no one can
// be made owner.
func (s *UserService) UpdateRole(ctx context.Context, userID, orgID uuid.UUID, role string) error {
	if !AssignableRole(role) {
		return ErrInvalidRole
	}
	current, err := s.memberRole(ctx, userID, orgID)
	if err != nil {
		return err
	}
	if current == RoleOwner {
		return ErrOwnerImmutable
	}
	_, err = s.pg.Pool.Exec(ctx, `
		UPDATE organization_members
		SET role = $1, updated_at = NOW()
		WHERE user_id = $2 AND org_id = $3 AND deleted_at IS NULL`, role, userID, orgID)
	return err
}

// DeleteUser removes userID from orgID. It ends their membership only: their
// account, and every other workspace they belong to, are untouched. The owner
// can't be removed (transfer ownership first).
func (s *UserService) DeleteUser(ctx context.Context, userID, orgID uuid.UUID, actorID uuid.UUID) error {
	current, err := s.memberRole(ctx, userID, orgID)
	if err != nil {
		return err
	}
	if current == RoleOwner {
		return ErrOwnerImmutable
	}
	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		UPDATE organization_members SET deleted_at = NOW(), deleted_by = $1, updated_at = NOW()
		WHERE user_id = $2 AND org_id = $3 AND deleted_at IS NULL`, actorID, userID, orgID); err != nil {
		return err
	}
	// Their next login lands in a workspace they still belong to.
	if _, err := tx.Exec(ctx, `UPDATE users SET active_org_id = NULL WHERE id = $1 AND active_org_id = $2`, userID, orgID); err != nil {
		return err
	}
	// External MCP tokens they minted for this workspace die with the membership.
	if _, err := tx.Exec(ctx, RevokeMemberTokensSQL, orgID, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// TransferOwnership makes newOwnerID the owner of orgID; the current owner
// (who must be actorID) becomes an admin.
func (s *UserService) TransferOwnership(ctx context.Context, orgID, actorID, newOwnerID uuid.UUID) error {
	actorRole, err := s.memberRole(ctx, actorID, orgID)
	if err != nil {
		return err
	}
	if actorRole != RoleOwner {
		return ErrOwnerOnly
	}
	if actorID == newOwnerID {
		return nil
	}
	if _, err := s.memberRole(ctx, newOwnerID, orgID); err != nil {
		return err
	}
	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Demote first: at most one active owner per workspace (migration 075).
	if _, err := tx.Exec(ctx, `UPDATE organization_members SET role = 'admin', updated_at = NOW()
		WHERE org_id = $1 AND user_id = $2 AND deleted_at IS NULL`, orgID, actorID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE organization_members SET role = 'owner', updated_at = NOW()
		WHERE org_id = $1 AND user_id = $2 AND deleted_at IS NULL`, orgID, newOwnerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE organizations SET created_by = COALESCE(created_by, $2) WHERE id = $1`, orgID, actorID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *UserService) memberRole(ctx context.Context, userID, orgID uuid.UUID) (string, error) {
	var role string
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT role FROM organization_members
		WHERE user_id = $1 AND org_id = $2 AND deleted_at IS NULL`, userID, orgID).Scan(&role)
	if err != nil {
		return "", ErrNotAMember
	}
	return role, nil
}

// GetUser returns a single org-scoped user, or nil if not found.
func (s *UserService) GetUser(ctx context.Context, userID, orgID uuid.UUID) (*UserDTO, error) {
	var u UserDTO
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT u.id, u.email, u.name, om.role, u.status, u.last_login, u.login_count, o.plan,
		       u.onboarding_completed_at IS NOT NULL, u.card_tour_completed_at IS NOT NULL, u.email_verified_at IS NOT NULL
		FROM users u
		JOIN organization_members om ON om.user_id = u.id
		JOIN organizations o ON o.id = om.org_id
		WHERE u.id = $1 AND om.org_id = $2 AND u.deleted_at IS NULL AND om.deleted_at IS NULL`,
		userID, orgID).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.Status, &u.LastLogin, &u.LoginCount, &u.Plan, &u.OnboardingCompleted, &u.CardTourCompleted, &u.EmailVerified)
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
// as seen â€” independent of CompleteOnboarding, so finishing one never marks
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
