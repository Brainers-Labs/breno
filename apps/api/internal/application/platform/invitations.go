package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

const invitationTTL = 7 * 24 * time.Hour

var (
	// ErrInvitationNotFound covers an unknown, already-resolved, or expired token.
	ErrInvitationNotFound = errors.New("invitation not found or no longer valid")
	// ErrInvitationEmailMismatch: an email invite can only be accepted by the
	// address it was sent to.
	ErrInvitationEmailMismatch = errors.New("this invitation was sent to a different email address")
	// ErrInvitationWrongType: accept is for email invites, request is for links.
	ErrInvitationWrongType = errors.New("invitation cannot be used that way")
	// ErrInvitationBadRequest: malformed create input.
	ErrInvitationBadRequest = errors.New("invalid invitation request")
	// ErrAlreadyMember: the target already belongs to the org.
	ErrAlreadyMember = errors.New("user is already a member of this organization")
)

// InvitationSender delivers an email invitation. Mirrors PasswordResetSender:
// when unset (dev), the service logs the accept URL instead of sending.
type InvitationSender interface {
	SendInvitation(ctx context.Context, email, orgName, role, rawToken string) error
}

// InvitationService owns the org-invitation lifecycle for PE Phase B.
type InvitationService struct {
	pg     *postgres.Client
	sender InvitationSender
	log    *slog.Logger
}

func NewInvitationService(pg *postgres.Client) *InvitationService {
	return &InvitationService{pg: pg, log: slog.Default()}
}

// SetSender wires the email delivery channel (SMTP, etc.).
func (s *InvitationService) SetSender(sender InvitationSender) { s.sender = sender }

// Invitation is the admin-facing view of an outstanding invite/request.
type Invitation struct {
	ID             string    `json:"id"`
	OrgID          string    `json:"org_id"`
	InviteType     string    `json:"invite_type"`
	Email          *string   `json:"email,omitempty"`
	Role           string    `json:"role"`
	Status         string    `json:"status"`
	RequestedBy    *string   `json:"requested_by,omitempty"`
	RequesterEmail *string   `json:"requester_email,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	ExpiresAt      time.Time `json:"expires_at"`
	// Token is only ever populated on creation of a LINK invite, so the admin can
	// copy the share URL. It is never returned by List (only the hash is stored).
	Token string `json:"token,omitempty"`
}

// InvitationPreview is what the accept/join page shows before a decision.
type InvitationPreview struct {
	OrgName    string  `json:"org_name"`
	Role       string  `json:"role"`
	InviteType string  `json:"invite_type"`
	Email      *string `json:"email,omitempty"`
	Status     string  `json:"status"`
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// CreateInvitation issues an email or link invite for an org. Returns the raw
// token: for a link invite the caller (admin) copies it into a share URL; for an
// email invite it is handed to the sender and NOT surfaced to the admin.
func (s *InvitationService) CreateInvitation(ctx context.Context, orgID, invitedBy uuid.UUID, inviteType, email, role string) (*Invitation, error) {
	inviteType = strings.ToLower(strings.TrimSpace(inviteType))
	if inviteType != "email" && inviteType != "link" {
		return nil, ErrInvitationBadRequest
	}
	role = strings.ToLower(strings.TrimSpace(role))
	if role == "" {
		role = RoleMember
	}
	if !AssignableRole(role) {
		return nil, ErrInvalidRole
	}
	var emailPtr *string
	if inviteType == "email" {
		email = strings.ToLower(strings.TrimSpace(email))
		if email == "" || !strings.Contains(email, "@") {
			return nil, ErrInvitationBadRequest
		}
		// Refuse if the address is already an active member of this org.
		var exists bool
		if err := s.pg.Pool.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM organization_members m
				JOIN users u ON u.id = m.user_id
				WHERE m.org_id = $1 AND lower(u.email) = $2 AND m.deleted_at IS NULL)`,
			orgID, email).Scan(&exists); err != nil {
			return nil, err
		}
		if exists {
			return nil, ErrAlreadyMember
		}
		emailPtr = &email
	}

	rawToken := uuid.NewString() + uuid.NewString()
	tokenHash := hashToken(rawToken)
	expiresAt := time.Now().Add(invitationTTL)

	// A fresh pending invite supersedes any prior pending one for the same email
	// (the partial unique index enforces one-at-a-time).
	if inviteType == "email" {
		_, _ = s.pg.Pool.Exec(ctx, `
			UPDATE org_invitations SET status = 'revoked', resolved_at = NOW()
			WHERE org_id = $1 AND invite_type = 'email' AND status = 'pending' AND lower(email) = $2`,
			orgID, email)
	}

	var inv Invitation
	err := s.pg.Pool.QueryRow(ctx, `
		INSERT INTO org_invitations (org_id, invite_type, email, role, token_hash, invited_by, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, org_id, invite_type, email, role, status, created_at, expires_at`,
		orgID, inviteType, emailPtr, role, tokenHash, invitedBy, expiresAt,
	).Scan(&inv.ID, &inv.OrgID, &inv.InviteType, &inv.Email, &inv.Role, &inv.Status, &inv.CreatedAt, &inv.ExpiresAt)
	if err != nil {
		return nil, fmt.Errorf("failed to create invitation: %w", err)
	}

	if inviteType == "email" {
		orgName := s.orgName(ctx, orgID)
		if s.sender != nil {
			if err := s.sender.SendInvitation(ctx, email, orgName, role, rawToken); err != nil {
				s.log.Error("failed to send invitation email", "email", email, "error", err)
			}
		} else if s.log != nil {
			// Dev: no SMTP configured — log the token so the flow is exercisable.
			s.log.Warn("invitation issued but no sender configured; logging token for dev only",
				"email", email, "org", orgName, "invite_token", rawToken)
		}
		// Never leak the token to the admin for an email invite.
		return &inv, nil
	}

	// Link invite: hand the token back so the admin can build the share URL.
	inv.Token = rawToken
	return &inv, nil
}

// ListInvitations returns the org's outstanding invites and join requests.
func (s *InvitationService) ListInvitations(ctx context.Context, orgID uuid.UUID) ([]Invitation, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT i.id, i.org_id, i.invite_type, i.email, i.role, i.status,
		       i.requested_by::text, ru.email, i.created_at, i.expires_at
		FROM org_invitations i
		LEFT JOIN users ru ON ru.id = i.requested_by
		WHERE i.org_id = $1 AND i.status IN ('pending','requested')
		ORDER BY i.created_at DESC`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Invitation, 0)
	for rows.Next() {
		var inv Invitation
		if err := rows.Scan(&inv.ID, &inv.OrgID, &inv.InviteType, &inv.Email, &inv.Role,
			&inv.Status, &inv.RequestedBy, &inv.RequesterEmail, &inv.CreatedAt, &inv.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

// RevokeInvitation cancels an outstanding invite/request. Org-scoped so an admin
// can only revoke their own org's invitations.
func (s *InvitationService) RevokeInvitation(ctx context.Context, orgID, id uuid.UUID) error {
	ct, err := s.pg.Pool.Exec(ctx, `
		UPDATE org_invitations SET status = 'revoked', resolved_at = NOW()
		WHERE id = $1 AND org_id = $2 AND status IN ('pending','requested')`, id, orgID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrInvitationNotFound
	}
	return nil
}

// lookupValid resolves a raw token to a live (pending/requested), unexpired
// invitation, or ErrInvitationNotFound.
func (s *InvitationService) lookupValid(ctx context.Context, rawToken string) (id, orgID uuid.UUID, inviteType, role, status string, email *string, expiresAt time.Time, err error) {
	err = s.pg.Pool.QueryRow(ctx, `
		SELECT id, org_id, invite_type, role, status, email, expires_at
		FROM org_invitations
		WHERE token_hash = $1 AND status IN ('pending','requested')`,
		hashToken(rawToken)).Scan(&id, &orgID, &inviteType, &role, &status, &email, &expiresAt)
	if err != nil {
		err = ErrInvitationNotFound
		return
	}
	if time.Now().After(expiresAt) {
		_, _ = s.pg.Pool.Exec(ctx, `UPDATE org_invitations SET status = 'expired', resolved_at = NOW() WHERE id = $1`, id)
		err = ErrInvitationNotFound
	}
	return
}

// PreviewInvitation shows the org/role behind a token so the accept page can
// render before the user commits.
func (s *InvitationService) PreviewInvitation(ctx context.Context, rawToken string) (*InvitationPreview, error) {
	_, orgID, inviteType, role, status, email, _, err := s.lookupValid(ctx, rawToken)
	if err != nil {
		return nil, err
	}
	return &InvitationPreview{
		OrgName:    s.orgName(ctx, orgID),
		Role:       role,
		InviteType: inviteType,
		Email:      email,
		Status:     status,
	}, nil
}

// AcceptInvitation completes an EMAIL invite: the authenticated caller must be
// the invited address; on success they become a member and the invite closes.
func (s *InvitationService) AcceptInvitation(ctx context.Context, rawToken string, userID uuid.UUID) (orgID uuid.UUID, err error) {
	id, orgID, inviteType, role, _, email, _, err := s.lookupValid(ctx, rawToken)
	if err != nil {
		return uuid.Nil, err
	}
	if inviteType != "email" {
		return uuid.Nil, ErrInvitationWrongType
	}
	var callerEmail string
	if err := s.pg.Pool.QueryRow(ctx, `SELECT lower(email) FROM users WHERE id = $1`, userID).Scan(&callerEmail); err != nil {
		return uuid.Nil, ErrInvitationNotFound
	}
	if email == nil || callerEmail != *email {
		return uuid.Nil, ErrInvitationEmailMismatch
	}
	if err := s.addMember(ctx, orgID, userID, role); err != nil {
		return uuid.Nil, err
	}
	_, _ = s.pg.Pool.Exec(ctx, `UPDATE org_invitations SET status = 'accepted', accepted_by = $1, resolved_at = NOW() WHERE id = $2`, userID, id)
	return orgID, nil
}

// RequestToJoin records that an authenticated user opened a LINK invite and wants
// in. It moves the invite to 'requested' for an admin to approve. Idempotent for
// the same requester.
func (s *InvitationService) RequestToJoin(ctx context.Context, rawToken string, userID uuid.UUID) (orgID uuid.UUID, err error) {
	id, orgID, inviteType, _, status, _, _, err := s.lookupValid(ctx, rawToken)
	if err != nil {
		return uuid.Nil, err
	}
	if inviteType != "link" {
		return uuid.Nil, ErrInvitationWrongType
	}
	// Already a member? Nothing to request.
	var member bool
	if err := s.pg.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM organization_members WHERE org_id = $1 AND user_id = $2 AND deleted_at IS NULL)`, orgID, userID).Scan(&member); err == nil && member {
		return uuid.Nil, ErrAlreadyMember
	}
	if status == "requested" {
		// Preserve the first requester; a link invite is single-use.
		return orgID, nil
	}
	_, err = s.pg.Pool.Exec(ctx, `UPDATE org_invitations SET status = 'requested', requested_by = $1 WHERE id = $2`, userID, id)
	if err != nil {
		return uuid.Nil, err
	}
	return orgID, nil
}

// ApproveRequest turns a link-invite join request into a membership. Org-scoped
// to the approving admin's org.
func (s *InvitationService) ApproveRequest(ctx context.Context, orgID, id uuid.UUID) error {
	var requestedBy *uuid.UUID
	var role string
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT requested_by, role FROM org_invitations
		WHERE id = $1 AND org_id = $2 AND invite_type = 'link' AND status = 'requested'`, id, orgID).Scan(&requestedBy, &role)
	if err != nil || requestedBy == nil {
		return ErrInvitationNotFound
	}
	if err := s.addMember(ctx, orgID, *requestedBy, role); err != nil {
		return err
	}
	_, _ = s.pg.Pool.Exec(ctx, `UPDATE org_invitations SET status = 'approved', accepted_by = $1, resolved_at = NOW() WHERE id = $2`, *requestedBy, id)
	return nil
}

// addMember inserts (or re-activates) a membership. Re-activation matters: a user
// removed from an org and re-invited should rejoin rather than hit the unique
// constraint. An active member keeps their current role: accepting an invite
// must never change it (it could otherwise demote the owner).
func (s *InvitationService) addMember(ctx context.Context, orgID, userID uuid.UUID, role string) error {
	_, err := s.pg.Pool.Exec(ctx, `
		INSERT INTO organization_members (org_id, user_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (org_id, user_id)
		DO UPDATE SET
			role = CASE WHEN organization_members.deleted_at IS NULL
			            THEN organization_members.role ELSE EXCLUDED.role END,
			deleted_at = NULL, deleted_by = NULL, updated_at = NOW()`,
		orgID, userID, role)
	if err != nil {
		return fmt.Errorf("failed to add member: %w", err)
	}
	return nil
}

func (s *InvitationService) orgName(ctx context.Context, orgID uuid.UUID) string {
	var name string
	if err := s.pg.Pool.QueryRow(ctx, `SELECT name FROM organizations WHERE id = $1`, orgID).Scan(&name); err != nil {
		return "an organization"
	}
	return name
}
