package platform

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// ErrNotAMember is returned when a user tries to switch into an organization
// they do not belong to. The membership check is the security boundary for org
// switching — RLS is only the backstop, so the token must never be minted for an
// org the caller has no active membership row in.
var ErrNotAMember = errors.New("you are not a member of that organization")

// ErrOrgNameRequired is returned when creating an organization without a name.
var ErrOrgNameRequired = errors.New("organization name is required")

// OrgSummary is one membership in the caller's org list: the org's identity and
// edition plus the caller's role in it and whether it is currently active.
type OrgSummary struct {
	OrgID       string `json:"org_id"`
	Name        string `json:"name"`
	AccountType string `json:"account_type"`
	Plan        string `json:"plan"`
	Role        string `json:"role"`
	IsActive    bool   `json:"is_active"`
}

// ListMyOrganizations returns every organization the user is an active member
// of, with the caller's per-org role and which one is currently active. The
// active org sorts first. organizations/organization_members are not under RLS,
// so this correctly sees every org the user belongs to, not just the current one.
func (s *AuthService) ListMyOrganizations(ctx context.Context, userID uuid.UUID) ([]OrgSummary, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT o.id, o.name, o.account_type, o.plan, m.role,
		       COALESCE(o.id = u.active_org_id, false) AS is_active
		FROM organization_members m
		JOIN organizations o ON o.id = m.org_id AND o.deleted_at IS NULL
		JOIN users u ON u.id = m.user_id
		WHERE m.user_id = $1 AND m.deleted_at IS NULL
		ORDER BY is_active DESC, o.name ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orgs := make([]OrgSummary, 0)
	for rows.Next() {
		var o OrgSummary
		if err := rows.Scan(&o.OrgID, &o.Name, &o.AccountType, &o.Plan, &o.Role, &o.IsActive); err != nil {
			return nil, err
		}
		orgs = append(orgs, o)
	}
	return orgs, rows.Err()
}

// SwitchOrganization re-issues a session scoped to targetOrgID after verifying
// the user actively belongs to it, and persists the choice as the user's active
// org so it survives future logins. The returned session carries the caller's
// role *in that org* (they may be Admin in one and a plain member in another)
// and the target org's edition/plan, so the client's edition gate follows.
func (s *AuthService) SwitchOrganization(ctx context.Context, userID, targetOrgID uuid.UUID, device, browser, os, ip, country string) (*LoginResult, error) {
	var role string
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT role FROM organization_members
		WHERE user_id = $1 AND org_id = $2 AND deleted_at IS NULL`, userID, targetOrgID).Scan(&role)
	if err != nil {
		return nil, ErrNotAMember
	}

	// Persist the choice before minting so a later login resolves to it.
	if _, err := s.pg.Pool.Exec(ctx, `UPDATE users SET active_org_id = $1 WHERE id = $2`, targetOrgID, userID); err != nil {
		return nil, err
	}

	return s.issueSession(ctx, userID, targetOrgID, role, device, browser, os, ip, country)
}

// CreateOrganizationForUser lets an already-authenticated user spin up an
// additional organization and immediately switch into it as its Admin. It mirrors
// the org-creation half of Register (org + Admin membership + Organization Owner
// RBAC role) but reuses the existing user, and sets the new org active so the
// caller lands in it. This is the personal→organization upgrade path.
func (s *AuthService) CreateOrganizationForUser(ctx context.Context, userID uuid.UUID, name, accountType, plan, device, browser, os, ip, country string) (*LoginResult, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrOrgNameRequired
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

	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var orgID uuid.UUID
	if err := tx.QueryRow(ctx,
		`INSERT INTO organizations (name, account_type, plan, created_by) VALUES ($1, $2, $3, $4) RETURNING id`,
		name, accountType, plan, userID).Scan(&orgID); err != nil {
		return nil, fmt.Errorf("failed to create organization: %w", err)
	}

	// The creator is this org's Admin (independent of their role elsewhere).
	if _, err := tx.Exec(ctx, `
		INSERT INTO organization_members (org_id, user_id, role)
		VALUES ($1, $2, 'Admin')`, orgID, userID); err != nil {
		return nil, fmt.Errorf("failed to create membership: %w", err)
	}

	// Grant the Organization Owner RBAC role (migration 009/017) so the admin
	// isn't 403'd from its own org's admin routes. user_roles is not org-scoped
	// today; ON CONFLICT keeps this idempotent if the user already owns one.
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_roles (user_id, role_id)
		VALUES ($1, '00000000-0000-0000-0000-000000000011')
		ON CONFLICT DO NOTHING`, userID); err != nil {
		return nil, fmt.Errorf("failed to assign owner role: %w", err)
	}

	if _, err := tx.Exec(ctx, `UPDATE users SET active_org_id = $1 WHERE id = $2`, orgID, userID); err != nil {
		return nil, fmt.Errorf("failed to set active org: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return s.issueSession(ctx, userID, orgID, "Admin", device, browser, os, ip, country)
}
