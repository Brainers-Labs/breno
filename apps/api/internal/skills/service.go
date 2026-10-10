package skills

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"company-brain/api/internal/governance/actionpolicy"

	"github.com/google/uuid"
)

// Auditor records skill changes.
type Auditor interface {
	Write(ctx context.Context, orgID, userID uuid.UUID, act, resourceID string, details map[string]any) error
}

// Actor is who is asking.
type Actor struct {
	OrgID, UserID uuid.UUID
	Role          string
}

func (a Actor) canReview() bool {
	return actionpolicy.IsManager(a.Role)
}

// Service manages skills.
type Service struct {
	repo  *Repository
	audit Auditor
	now   func() time.Time
}

func NewService(repo *Repository, audit Auditor) *Service {
	return &Service{repo: repo, audit: audit, now: time.Now}
}

// DraftInput is a new draft: a new skill (Name) or the next version of one.
type DraftInput struct {
	Name string `json:"name"`
	// Category and Description list the skill in the library (SKILL.md's
	// front matter); optional.
	Category    string `json:"category"`
	Description string `json:"description"`
	Content
	LibraryKey string         `json:"-"`
	Source     string         `json:"-"`
	SourceRef  map[string]any `json:"-"`
}

// Draft stores a candidate version. Anyone above viewer can propose how the
// organization does something; it isn't used until an owner or admin
// approves it.
func (s *Service) Draft(ctx context.Context, a Actor, skillID *uuid.UUID, in DraftInput) (*Skill, error) {
	if a.Role == actionpolicy.RoleViewer || a.Role == "" {
		return nil, ErrViewer
	}
	if err := in.Content.Normalize(); err != nil {
		return nil, err
	}
	source := in.Source
	if source == "" {
		source = SourceManual
	}
	by := a.UserID
	v := &Version{State: StateCandidate, Content: in.Content, Source: source, SourceRef: in.SourceRef, CreatedBy: &by}
	var id uuid.UUID
	if skillID == nil {
		name := strings.TrimSpace(in.Name)
		if name == "" || utf8.RuneCountInString(name) > 100 {
			return nil, invalid("name must be 1–100 characters")
		}
		meta, err := cleanMeta(in)
		if err != nil {
			return nil, err
		}
		sk, err := s.repo.CreateWithDraft(ctx, a.OrgID, name, a.UserID, meta, v)
		if err != nil {
			return nil, err
		}
		id = sk.ID
	} else {
		id = *skillID
		if err := s.repo.AddVersion(ctx, a.OrgID, id, v); err != nil {
			return nil, err
		}
		if in.Category != "" || in.Description != "" {
			meta, err := cleanMeta(in)
			if err != nil {
				return nil, err
			}
			if err := s.repo.SetMeta(ctx, a.OrgID, id, meta); err != nil {
				return nil, err
			}
		}
	}
	s.write(ctx, a, "skill.drafted", id, map[string]any{"version": v.Version, "source": source})
	return s.repo.Get(ctx, a.OrgID, id)
}

// Review approves or rejects a candidate (owners and admins).
func (s *Service) Review(ctx context.Context, a Actor, skillID uuid.UUID, version int, approve bool, note string) (*Skill, error) {
	if !a.canReview() {
		return nil, ErrForbidden
	}
	if utf8.RuneCountInString(note) > 2000 {
		return nil, invalid("note is too long")
	}
	if err := s.repo.Review(ctx, a.OrgID, skillID, version, approve, a.UserID, strings.TrimSpace(note), s.now()); err != nil {
		return nil, err
	}
	act := "skill.rejected"
	if approve {
		act = "skill.approved"
	}
	s.write(ctx, a, act, skillID, map[string]any{"version": version, "note": note})
	return s.repo.Get(ctx, a.OrgID, skillID)
}

// Restore makes an earlier version current again, as a new approved
// version (history is never rewritten).
func (s *Service) Restore(ctx context.Context, a Actor, skillID uuid.UUID, version int) (*Skill, error) {
	if !a.canReview() {
		return nil, ErrForbidden
	}
	old, err := s.repo.Version(ctx, a.OrgID, skillID, version)
	if err != nil {
		return nil, err
	}
	if old.State == StateCandidate || old.State == StateRejected {
		return nil, ErrNotApprovable // never reviewed or refused: draft it again instead
	}
	now := s.now()
	by := a.UserID
	based := old.Version
	v := &Version{State: StateApproved, Content: old.Content, Source: SourceRevert, SourceRef: map[string]any{"restored_version": old.Version},
		BasedOn: &based, CreatedBy: &by, ReviewedBy: &by, ReviewedAt: &now, ReviewNote: "restored v" + strconv.Itoa(old.Version), LastValidated: &now}
	if err := s.repo.AddVersion(ctx, a.OrgID, skillID, v); err != nil {
		return nil, err
	}
	s.write(ctx, a, "skill.restored", skillID, map[string]any{"restored_version": old.Version, "new_version": v.Version})
	return s.repo.Get(ctx, a.OrgID, skillID)
}

// Validate records that the approved version is still how things are done.
func (s *Service) Validate(ctx context.Context, a Actor, skillID uuid.UUID) (*Skill, error) {
	if !a.canReview() {
		return nil, ErrForbidden
	}
	if err := s.repo.MarkValidated(ctx, a.OrgID, skillID, s.now()); err != nil {
		return nil, err
	}
	s.write(ctx, a, "skill.validated", skillID, nil)
	return s.repo.Get(ctx, a.OrgID, skillID)
}

// SetArchived archives or restores a skill (owners and admins). Archived
// skills stop reaching agents.
func (s *Service) SetArchived(ctx context.Context, a Actor, skillID uuid.UUID, archived bool) (*Skill, error) {
	if !a.canReview() {
		return nil, ErrForbidden
	}
	status := StatusActive
	if archived {
		status = StatusArchived
	}
	if err := s.repo.SetStatus(ctx, a.OrgID, skillID, status); err != nil {
		return nil, err
	}
	s.write(ctx, a, "skill."+status, skillID, nil)
	return s.repo.Get(ctx, a.OrgID, skillID)
}

func (s *Service) List(ctx context.Context, orgID uuid.UUID, includeArchived bool) ([]*Skill, error) {
	return s.repo.List(ctx, orgID, includeArchived)
}

func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (*Skill, error) {
	return s.repo.Get(ctx, orgID, id)
}

func (s *Service) Versions(ctx context.Context, orgID, id uuid.UUID) ([]*Version, error) {
	if _, err := s.repo.Get(ctx, orgID, id); err != nil {
		return nil, err
	}
	return s.repo.Versions(ctx, orgID, id)
}

// ApprovedSkill is a skill as an agent uses it: its approved version only.
type ApprovedSkill struct {
	ID      uuid.UUID
	Name    string
	Version int
	Content Content
}

// ErrNotUsable: a skill that can't be attached to (or used by) an agent.
var ErrNotUsable = errors.New("skill can't be used by agents")

// Approved returns the approved versions of the given skills, in order.
// Skills without an approved version, archived or unknown ones are
// skipped at run time; strict mode (for attaching) reports them instead.
func (s *Service) Approved(ctx context.Context, orgID uuid.UUID, ids []uuid.UUID, strict bool) ([]ApprovedSkill, error) {
	out := []ApprovedSkill{}
	for _, id := range ids {
		sk, err := s.repo.Get(ctx, orgID, id)
		if errors.Is(err, ErrNotFound) {
			if strict {
				return nil, invalid("a skill to attach wasn't found in this workspace")
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		if sk.Status != StatusActive || sk.Approved == nil {
			if strict {
				return nil, invalid("%q has no approved version yet; approve it before an agent can use it", sk.Name)
			}
			continue
		}
		out = append(out, ApprovedSkill{ID: sk.ID, Name: sk.Name, Version: sk.Approved.Version, Content: sk.Approved.Content})
	}
	return out, nil
}

func (s *Service) write(ctx context.Context, a Actor, act string, id uuid.UUID, details map[string]any) {
	if s.audit != nil {
		_ = s.audit.Write(ctx, a.OrgID, a.UserID, act, id.String(), details)
	}
}
