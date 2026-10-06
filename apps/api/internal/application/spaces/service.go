package spaces

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
)

// Space is an intra-org knowledge partition (department, project, circle).
type Space struct {
	ID          string    `json:"id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Visibility  string    `json:"visibility"`
	CreatedBy   string    `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
	MemberCount int       `json:"member_count"`
	DocCount    int       `json:"doc_count"`
	MyRole      string    `json:"my_role,omitempty"`
}

// Member is one user's membership in a space.
type Member struct {
	UserID    string    `json:"user_id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

// Share is one per-object read grant (6.4).
type Share struct {
	ID          string    `json:"id"`
	ObjectType  string    `json:"object_type"`
	ObjectID    string    `json:"object_id"`
	SubjectID   string    `json:"subject_id"`
	SubjectMail string    `json:"subject_email"`
	GrantedBy   string    `json:"granted_by"`
	CreatedAt   time.Time `json:"created_at"`
}

// Service manages spaces, membership, document assignment and shares.
type Service struct {
	pg  *postgres.Client
	log *slog.Logger
}

func NewService(pg *postgres.Client, log *slog.Logger) *Service {
	return &Service{pg: pg, log: log}
}

func (s *Service) CreateSpace(ctx context.Context, orgID, slug, name, description, visibility, createdBy string) (*Space, error) {
	if visibility == "" {
		visibility = "restricted"
	}
	if visibility != "open" && visibility != "restricted" {
		return nil, fmt.Errorf("spaces: visibility must be open or restricted")
	}
	if slug == "" || name == "" {
		return nil, fmt.Errorf("spaces: slug and name are required")
	}
	var sp Space
	err := s.pg.Pool.QueryRow(ctx, `
		INSERT INTO knowledge_spaces (org_id, slug, name, description, visibility, created_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, slug, name, description, visibility, created_by, created_at`,
		orgID, slug, name, description, visibility, createdBy,
	).Scan(&sp.ID, &sp.Slug, &sp.Name, &sp.Description, &sp.Visibility, &sp.CreatedBy, &sp.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("spaces: create: %w", err)
	}
	// The creator owns the space.
	if _, err := s.pg.Pool.Exec(ctx, `
		INSERT INTO knowledge_space_members (space_id, user_id, role) VALUES ($1, $2, 'owner')`,
		sp.ID, createdBy); err != nil {
		return nil, fmt.Errorf("spaces: seed owner: %w", err)
	}
	sp.MemberCount, sp.MyRole = 1, "owner"
	s.log.Info("knowledge space created", "org_id", orgID, "space", sp.Slug, "visibility", sp.Visibility)
	return &sp, nil
}

// ListSpaces returns the org's spaces with the caller's role attached.
func (s *Service) ListSpaces(ctx context.Context, orgID, userID string) ([]*Space, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT sp.id, sp.slug, sp.name, sp.description, sp.visibility, sp.created_by, sp.created_at,
		       (SELECT count(*) FROM knowledge_space_members m WHERE m.space_id = sp.id),
		       (SELECT count(*) FROM documents d WHERE d.space_id = sp.id AND d.deleted_at IS NULL),
		       COALESCE((SELECT m.role FROM knowledge_space_members m
		                 WHERE m.space_id = sp.id AND m.user_id = $2::uuid), '')
		FROM knowledge_spaces sp
		WHERE sp.org_id = $1 AND sp.deleted_at IS NULL
		ORDER BY sp.created_at`, orgID, UserOrNil(userID))
	if err != nil {
		return nil, fmt.Errorf("spaces: list: %w", err)
	}
	defer rows.Close()
	out := []*Space{}
	for rows.Next() {
		var sp Space
		if err := rows.Scan(&sp.ID, &sp.Slug, &sp.Name, &sp.Description, &sp.Visibility,
			&sp.CreatedBy, &sp.CreatedAt, &sp.MemberCount, &sp.DocCount, &sp.MyRole); err != nil {
			return nil, err
		}
		out = append(out, &sp)
	}
	return out, rows.Err()
}

// isOwner reports whether userID owns the space (org admins bypass in the handler).
func (s *Service) isOwner(ctx context.Context, orgID, spaceID, userID string) (bool, error) {
	var ok bool
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM knowledge_space_members m
			JOIN knowledge_spaces sp ON sp.id = m.space_id
			WHERE m.space_id = $1 AND m.user_id = $2::uuid AND m.role = 'owner'
			  AND sp.org_id = $3 AND sp.deleted_at IS NULL)`,
		spaceID, UserOrNil(userID), orgID).Scan(&ok)
	return ok, err
}

// AddMember upserts a membership. Only space owners (or org admins, enforced
// by the handler) may manage membership.
func (s *Service) AddMember(ctx context.Context, orgID, spaceID, userID, role, actorID string, actorIsAdmin bool) error {
	if role != "owner" && role != "contributor" && role != "viewer" {
		return fmt.Errorf("spaces: role must be owner, contributor or viewer")
	}
	if !actorIsAdmin {
		owner, err := s.isOwner(ctx, orgID, spaceID, actorID)
		if err != nil {
			return err
		}
		if !owner {
			return fmt.Errorf("spaces: only space owners manage membership")
		}
	}
	// Membership is only meaningful for org members of the same org.
	tag, err := s.pg.Pool.Exec(ctx, `
		INSERT INTO knowledge_space_members (space_id, user_id, role)
		SELECT sp.id, om.user_id, $3
		FROM knowledge_spaces sp
		JOIN organization_members om ON om.org_id = sp.org_id AND om.user_id = $2::uuid AND om.deleted_at IS NULL
		WHERE sp.id = $1 AND sp.org_id = $4 AND sp.deleted_at IS NULL
		ON CONFLICT (space_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
		spaceID, userID, role, orgID)
	if err != nil {
		return fmt.Errorf("spaces: add member: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("spaces: space not found or user is not an org member")
	}
	return nil
}

func (s *Service) RemoveMember(ctx context.Context, orgID, spaceID, userID, actorID string, actorIsAdmin bool) error {
	if !actorIsAdmin {
		owner, err := s.isOwner(ctx, orgID, spaceID, actorID)
		if err != nil {
			return err
		}
		if !owner {
			return fmt.Errorf("spaces: only space owners manage membership")
		}
	}
	_, err := s.pg.Pool.Exec(ctx, `
		DELETE FROM knowledge_space_members m
		USING knowledge_spaces sp
		WHERE m.space_id = sp.id AND m.space_id = $1 AND m.user_id = $2::uuid AND sp.org_id = $3`,
		spaceID, userID, orgID)
	return err
}

func (s *Service) ListMembers(ctx context.Context, orgID, spaceID string) ([]*Member, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT m.user_id, COALESCE(u.email, ''), m.role, m.created_at
		FROM knowledge_space_members m
		JOIN knowledge_spaces sp ON sp.id = m.space_id
		LEFT JOIN users u ON u.id = m.user_id
		WHERE m.space_id = $1 AND sp.org_id = $2 AND sp.deleted_at IS NULL
		ORDER BY m.created_at`, spaceID, orgID)
	if err != nil {
		return nil, fmt.Errorf("spaces: list members: %w", err)
	}
	defer rows.Close()
	out := []*Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UserID, &m.Email, &m.Role, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &m)
	}
	return out, rows.Err()
}

// AssignDocument moves a document into a space (or back to the commons with
// spaceID == ""). Actor must be a contributor/owner of the target space or an
// org admin; moving OUT of a restricted space requires the same on the source.
func (s *Service) AssignDocument(ctx context.Context, orgID, docID, spaceID, actorID string, actorIsAdmin bool) error {
	canPlace := func(space string) (bool, error) {
		if actorIsAdmin || space == "" {
			return true, nil
		}
		var ok bool
		err := s.pg.Pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM knowledge_space_members m
				WHERE m.space_id = $1 AND m.user_id = $2::uuid AND m.role IN ('owner','contributor'))`,
			space, UserOrNil(actorID)).Scan(&ok)
		return ok, err
	}

	var current *string
	if err := s.pg.Pool.QueryRow(ctx,
		`SELECT space_id FROM documents WHERE id = $1 AND org_id = $2 AND deleted_at IS NULL`,
		docID, orgID).Scan(&current); err != nil {
		return fmt.Errorf("spaces: document not found: %w", err)
	}
	if current != nil {
		ok, err := canPlace(*current)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("spaces: not a contributor of the document's current space")
		}
	}
	if spaceID != "" {
		ok, err := canPlace(spaceID)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("spaces: not a contributor of the target space")
		}
		tag, err := s.pg.Pool.Exec(ctx, `
			UPDATE documents d SET space_id = sp.id, updated_at = now()
			FROM knowledge_spaces sp
			WHERE d.id = $1 AND d.org_id = $2 AND sp.id = $3 AND sp.org_id = $2 AND sp.deleted_at IS NULL`,
			docID, orgID, spaceID)
		if err != nil {
			return fmt.Errorf("spaces: assign document: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("spaces: space not found in this org")
		}
		return nil
	}
	_, err := s.pg.Pool.Exec(ctx,
		`UPDATE documents SET space_id = NULL, updated_at = now() WHERE id = $1 AND org_id = $2`,
		docID, orgID)
	return err
}

// ShareDocument grants one user read on one document (6.4). The actor must be
// able to read the document themselves (checked by the handler via CanRead).
func (s *Service) ShareDocument(ctx context.Context, orgID, docID, subjectUserID, grantedBy string) (*Share, error) {
	var sh Share
	err := s.pg.Pool.QueryRow(ctx, `
		INSERT INTO knowledge_shares (org_id, object_type, object_id, subject_type, subject_id, permission, granted_by)
		SELECT $1, 'document', d.id, 'user', om.user_id, 'read', $4
		FROM documents d
		JOIN organization_members om ON om.org_id = d.org_id AND om.user_id = $3::uuid AND om.deleted_at IS NULL
		WHERE d.id = $2 AND d.org_id = $1 AND d.deleted_at IS NULL
		ON CONFLICT (object_type, object_id, subject_type, subject_id) DO UPDATE SET granted_by = EXCLUDED.granted_by
		RETURNING id, object_type, object_id, subject_id, granted_by, created_at`,
		orgID, docID, subjectUserID, grantedBy,
	).Scan(&sh.ID, &sh.ObjectType, &sh.ObjectID, &sh.SubjectID, &sh.GrantedBy, &sh.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("spaces: share document (document or user not found in org?): %w", err)
	}
	s.log.Info("document shared", "org_id", orgID, "doc_id", docID, "subject", subjectUserID, "granted_by", grantedBy)
	return &sh, nil
}

// RevokeShare removes one share of docID. Scoped to the document so a write
// on one document can't revoke grants on another.
func (s *Service) RevokeShare(ctx context.Context, orgID, docID, shareID string) error {
	_, err := s.pg.Pool.Exec(ctx,
		`DELETE FROM knowledge_shares
		 WHERE id = $1 AND org_id = $2 AND object_type = 'document' AND object_id = $3`,
		shareID, orgID, docID)
	return err
}

func (s *Service) ListShares(ctx context.Context, orgID, docID string) ([]*Share, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT sh.id, sh.object_type, sh.object_id, sh.subject_id, COALESCE(u.email,''), sh.granted_by, sh.created_at
		FROM knowledge_shares sh
		LEFT JOIN users u ON u.id = sh.subject_id
		WHERE sh.org_id = $1 AND sh.object_type = 'document' AND sh.object_id = $2
		ORDER BY sh.created_at`, orgID, docID)
	if err != nil {
		return nil, fmt.Errorf("spaces: list shares: %w", err)
	}
	defer rows.Close()
	out := []*Share{}
	for rows.Next() {
		var sh Share
		if err := rows.Scan(&sh.ID, &sh.ObjectType, &sh.ObjectID, &sh.SubjectID, &sh.SubjectMail, &sh.GrantedBy, &sh.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &sh)
	}
	return out, rows.Err()
}

// FilterReadable returns the subset of ids the user may read (ADR-010), for
// batch checks on already-fetched pages.
func (s *Service) FilterReadable(ctx context.Context, orgID, userID string, ids []string) (map[string]bool, error) {
	if len(ids) == 0 {
		return map[string]bool{}, nil
	}
	q := fmt.Sprintf(`
		SELECT d.id FROM documents d
		WHERE d.id = ANY($1) AND d.org_id = $2 AND d.deleted_at IS NULL AND %s`,
		DocReadPredicate("d", 3))
	rows, err := s.pg.Pool.Query(ctx, q, ids, orgID, UserOrNil(userID))
	if err != nil {
		return nil, fmt.Errorf("spaces: filter readable: %w", err)
	}
	defer rows.Close()
	out := make(map[string]bool, len(ids))
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// CanRead evaluates the ADR-010 read rule for one document.
func (s *Service) CanRead(ctx context.Context, orgID, docID, userID string) (bool, error) {
	q := fmt.Sprintf(`
		SELECT EXISTS (
			SELECT 1 FROM documents d
			WHERE d.id = $1 AND d.org_id = $2 AND d.deleted_at IS NULL AND %s)`,
		DocReadPredicate("d", 3))
	var ok bool
	err := s.pg.Pool.QueryRow(ctx, q, docID, orgID, UserOrNil(userID)).Scan(&ok)
	return ok, err
}
