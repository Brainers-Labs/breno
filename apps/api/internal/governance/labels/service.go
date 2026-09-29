package labels

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

// Service is the governance label API — extends RBAC, does not replace it.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service { return &Service{repo: repo} }

func (s *Service) CreateLabel(ctx context.Context, workspaceID uuid.UUID, name, sensitivity, description string, createdBy *uuid.UUID) (*Label, error) {
	if workspaceID == uuid.Nil {
		return nil, fmt.Errorf("workspace_id required")
	}
	if name == "" {
		return nil, fmt.Errorf("label name required")
	}
	if !IsValidSensitivity(sensitivity) {
		return nil, fmt.Errorf("invalid sensitivity %q", sensitivity)
	}
	l := &Label{
		ID:          uuid.New(),
		WorkspaceID: workspaceID,
		Name:        name,
		Sensitivity: sensitivity,
		Description: description,
		CreatedBy:   createdBy,
	}
	if err := s.repo.CreateLabel(ctx, l); err != nil {
		return nil, err
	}
	return l, nil
}

func (s *Service) GetLabel(ctx context.Context, id uuid.UUID) (*Label, error) {
	if id == uuid.Nil {
		return nil, fmt.Errorf("label id required")
	}
	return s.repo.GetLabel(ctx, id)
}

func (s *Service) ListLabels(ctx context.Context, workspaceID uuid.UUID) ([]*Label, error) {
	if workspaceID == uuid.Nil {
		return nil, fmt.Errorf("workspace_id required")
	}
	return s.repo.ListLabels(ctx, workspaceID)
}

func (s *Service) DeleteLabel(ctx context.Context, workspaceID, id uuid.UUID) error {
	if workspaceID == uuid.Nil || id == uuid.Nil {
		return fmt.Errorf("workspace_id and label id required")
	}
	return s.repo.DeleteLabel(ctx, workspaceID, id)
}

func (s *Service) GrantToRole(ctx context.Context, workspaceID, labelID, roleID uuid.UUID, grantedBy *uuid.UUID) (*Grant, error) {
	if workspaceID == uuid.Nil || labelID == uuid.Nil || roleID == uuid.Nil {
		return nil, fmt.Errorf("workspace_id, label_id, role_id required")
	}
	lbl, err := s.repo.GetLabel(ctx, labelID)
	if err != nil {
		return nil, err
	}
	if lbl.WorkspaceID != workspaceID {
		return nil, fmt.Errorf("label workspace mismatch")
	}
	g := &Grant{ID: uuid.New(), WorkspaceID: workspaceID, LabelID: labelID, RoleID: &roleID, GrantedBy: grantedBy}
	if err := s.repo.GrantLabel(ctx, g); err != nil {
		return nil, err
	}
	return g, nil
}

func (s *Service) GrantToUser(ctx context.Context, workspaceID, labelID, userID uuid.UUID, grantedBy *uuid.UUID) (*Grant, error) {
	if workspaceID == uuid.Nil || labelID == uuid.Nil || userID == uuid.Nil {
		return nil, fmt.Errorf("workspace_id, label_id, user_id required")
	}
	lbl, err := s.repo.GetLabel(ctx, labelID)
	if err != nil {
		return nil, err
	}
	if lbl.WorkspaceID != workspaceID {
		return nil, fmt.Errorf("label workspace mismatch")
	}
	g := &Grant{ID: uuid.New(), WorkspaceID: workspaceID, LabelID: labelID, UserID: &userID, GrantedBy: grantedBy}
	if err := s.repo.GrantLabel(ctx, g); err != nil {
		return nil, err
	}
	return g, nil
}

func (s *Service) RevokeGrant(ctx context.Context, workspaceID, grantID uuid.UUID) error {
	if workspaceID == uuid.Nil || grantID == uuid.Nil {
		return fmt.Errorf("workspace_id and grant_id required")
	}
	return s.repo.RevokeGrant(ctx, workspaceID, grantID)
}

func (s *Service) ListGrants(ctx context.Context, workspaceID uuid.UUID) ([]*Grant, error) {
	if workspaceID == uuid.Nil {
		return nil, fmt.Errorf("workspace_id required")
	}
	return s.repo.ListGrants(ctx, workspaceID)
}

// Allowed returns the set of sensitivities an actor may read (public+internal always).
func (s *Service) Allowed(ctx context.Context, workspaceID, userID uuid.UUID, roleIDs []uuid.UUID) (map[string]struct{}, error) {
	if workspaceID == uuid.Nil || userID == uuid.Nil {
		return nil, fmt.Errorf("workspace_id and user_id required")
	}
	return s.repo.AllowedSensitivities(ctx, workspaceID, userID, roleIDs)
}

// CanRead reports whether an actor with allowed set may read resourceSensitivity.
func CanRead(allowed map[string]struct{}, resourceSensitivity string) bool {
	if resourceSensitivity == "" {
		resourceSensitivity = DefaultSensitivity
	}
	if resourceSensitivity == SensitivityPublic || resourceSensitivity == SensitivityInternal {
		return true
	}
	_, ok := allowed[resourceSensitivity]
	return ok
}

// FilterSensitivities returns only records whose sensitivity the actor may read.
func FilterSensitivities(allowed map[string]struct{}, items []string) []string {
	out := make([]string, 0, len(items))
	for _, s := range items {
		if CanRead(allowed, s) {
			out = append(out, s)
		}
	}
	return out
}
