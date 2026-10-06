package spaces

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// DocAccess is what one caller may do to one document. It is the single
// source of the knowledge write rule; the HTTP guards and the Team page's
// role matrix (internal/team) describe exactly this.
//
// Rule (no per-document creator column exists yet):
//   - Read: DocReadPredicate (org commons, open spaces, space membership or a
//     per-user share). Sensitivity labels are checked by the caller on top.
//   - Write (rename/content/tags/space/share/link): readable AND not a viewer
//     AND (workspace manager, OR the document is in the org commons, OR the
//     caller is owner/contributor of the document's space).
//   - Delete: readable AND (workspace manager OR owner/contributor of the
//     document's space). Commons documents are deleted by managers only.
type DocAccess struct {
	Found     bool // the document exists in the org and is not deleted
	Readable  bool
	Writable  bool
	Deletable bool
	InSpace   bool
	SpaceRole string // caller's role in the document's space ("" if none)
}

// WriteRule applies the write/delete rule to an already-readable document.
// workspaceRole is the caller's membership role; manager is true for owner,
// super admin, admin (and platform super admins).
func WriteRule(workspaceRole string, manager, inSpace bool, spaceRole string) (write, del bool) {
	if workspaceRole == "viewer" {
		return false, false
	}
	if manager {
		return true, true
	}
	contributor := spaceRole == "owner" || spaceRole == "contributor"
	if !inSpace {
		return true, false
	}
	return contributor, contributor
}

// DocumentAccess evaluates DocAccess for userID on docID.
func (s *Service) DocumentAccess(ctx context.Context, orgID, docID, userID, workspaceRole string, manager bool) (DocAccess, error) {
	q := fmt.Sprintf(`
		SELECT d.space_id IS NOT NULL,
		       %s,
		       COALESCE((SELECT km.role FROM knowledge_space_members km
		                 WHERE km.space_id = d.space_id AND km.user_id = $3::uuid), '')
		FROM documents d
		WHERE d.id = $1 AND d.org_id = $2 AND d.deleted_at IS NULL`,
		DocReadPredicate("d", 3))
	var a DocAccess
	err := s.pg.Pool.QueryRow(ctx, q, docID, orgID, UserOrNil(userID)).Scan(&a.InSpace, &a.Readable, &a.SpaceRole)
	if errors.Is(err, pgx.ErrNoRows) {
		return DocAccess{}, nil
	}
	if err != nil {
		return DocAccess{}, fmt.Errorf("spaces: document access: %w", err)
	}
	a.Found = true
	if a.Readable {
		a.Writable, a.Deletable = WriteRule(workspaceRole, manager, a.InSpace, a.SpaceRole)
	}
	return a, nil
}
