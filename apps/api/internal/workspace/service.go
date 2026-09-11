package workspace

import (
	"context"
	"fmt"

	"company-brain/api/internal/infrastructure/database/postgres"

	"github.com/google/uuid"
)

// Reader resolves workspace vocabulary over the organizations table.
// It mirrors OrgAccountTypeReader but returns the typed Workspace alias.
type Reader interface {
	Get(ctx context.Context, workspaceID uuid.UUID) (*Workspace, error)
	AccountType(ctx context.Context, workspaceID uuid.UUID) (Type, error)
	ListForUser(ctx context.Context, userID uuid.UUID) ([]Summary, error)
	ResolveActive(ctx context.Context, userID uuid.UUID) (*Workspace, error)
}

// Service is the workspace domain service — thin wrapper, no new storage.
// Methods are <50 lines per engineering standard.
type Service struct {
	pg *postgres.Client
}

// NewService creates a workspace service backed by the existing pg client.
func NewService(pg *postgres.Client) *Service {
	return &Service{pg: pg}
}

func (s *Service) Get(ctx context.Context, workspaceID uuid.UUID) (*Workspace, error) {
	var w Workspace
	var accountType string
	err := s.pg.Pool.QueryRow(ctx,
		`SELECT id, name, account_type, plan, created_at, updated_at, deleted_at
		 FROM organizations WHERE id = $1 AND deleted_at IS NULL`, workspaceID).
		Scan(&w.ID, &w.Name, &accountType, &w.Plan, &w.CreatedAt, &w.UpdatedAt, &w.DeletedAt)
	if err != nil {
		return nil, fmt.Errorf("workspace %s: %w", workspaceID, err)
	}
	w.Type = fromOrgAccountType(accountType)
	return &w, nil
}

func (s *Service) AccountType(ctx context.Context, workspaceID uuid.UUID) (Type, error) {
	var accountType string
	if err := s.pg.Pool.QueryRow(ctx,
		`SELECT account_type FROM organizations WHERE id = $1`, workspaceID).Scan(&accountType); err != nil {
		return "", err
	}
	return fromOrgAccountType(accountType), nil
}

func (s *Service) ListForUser(ctx context.Context, userID uuid.UUID) ([]Summary, error) {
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
	var out []Summary
	for rows.Next() {
		var s0 Summary
		var accountType string
		if err := rows.Scan(&s0.WorkspaceID, &s0.Name, &accountType, &s0.Plan, &s0.Role, &s0.IsActive); err != nil {
			return nil, err
		}
		s0.Type = fromOrgAccountType(accountType)
		out = append(out, s0)
	}
	return out, rows.Err()
}

func (s *Service) ResolveActive(ctx context.Context, userID uuid.UUID) (*Workspace, error) {
	var activeID *uuid.UUID
	if err := s.pg.Pool.QueryRow(ctx,
		`SELECT active_org_id FROM users WHERE id = $1`, userID).Scan(&activeID); err != nil {
		return nil, err
	}
	if activeID == nil {
		return nil, fmt.Errorf("user %s has no active workspace", userID)
	}
	return s.Get(ctx, *activeID)
}

// IsMember checks membership — security boundary for workspace switch (arch §4).
func (s *Service) IsMember(ctx context.Context, userID, workspaceID uuid.UUID) (bool, error) {
	var exists bool
	err := s.pg.Pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM organization_members
		 WHERE user_id=$1 AND org_id=$2 AND deleted_at IS NULL)`, userID, workspaceID).Scan(&exists)
	return exists, err
}
