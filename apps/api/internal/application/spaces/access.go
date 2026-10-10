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
// Rule:
//   - Read: DocReadPredicate (private items: their creator only; otherwise
//     org commons, open spaces, space membership or a per-user share).
//     Sensitivity labels are checked by the caller on top.
//   - Write (rename/content/tags/space/share/link): readable AND not a viewer
//     AND (workspace manager, OR the document is in the org commons, OR the
//     caller is owner/contributor of the document's space).
//   - Delete: readable AND not a viewer AND (workspace manager, OR
//     owner/contributor of the document's space, OR the caller created the
//     document). Inside a space the space role governs edits, but a creator
//     may always delete (trash) their own item.
type DocAccess struct {
	Found     bool // the document exists in the org (and is live, unless trashed access was asked for)
	Readable  bool
	Writable  bool
	Deletable bool
	InSpace   bool
	SpaceRole string // caller's role in the document's space ("" if none)
	IsCreator bool   // the caller created the document
	Trashed   bool   // the document is in the trash (deleted_at set)
}

// WriteRule applies the write/delete rule to an already-readable document.
// workspaceRole is the caller's membership role; manager is true for owner,
// super admin, admin (and platform super admins); creator is true when the
// caller created the document.
func WriteRule(workspaceRole string, manager, inSpace bool, spaceRole string, creator bool) (write, del bool) {
	if workspaceRole == "viewer" {
		return false, false
	}
	if manager {
		return true, true
	}
	contributor := spaceRole == "owner" || spaceRole == "contributor"
	if !inSpace {
		return true, creator
	}
	return contributor, contributor || creator
}

// DocumentAccess evaluates DocAccess for userID on a live docID.
func (s *Service) DocumentAccess(ctx context.Context, orgID, docID, userID, workspaceRole string, manager bool) (DocAccess, error) {
	return s.documentAccess(ctx, orgID, docID, userID, workspaceRole, manager, false)
}

// TrashedDocumentAccess evaluates DocAccess for a document in the trash
// (restore / permanent delete). Found is false for a live document.
func (s *Service) TrashedDocumentAccess(ctx context.Context, orgID, docID, userID, workspaceRole string, manager bool) (DocAccess, error) {
	return s.documentAccess(ctx, orgID, docID, userID, workspaceRole, manager, true)
}

func (s *Service) documentAccess(ctx context.Context, orgID, docID, userID, workspaceRole string, manager, trashed bool) (DocAccess, error) {
	deleted := "d.deleted_at IS NULL"
	if trashed {
		deleted = "d.deleted_at IS NOT NULL"
	}
	q := fmt.Sprintf(`
		SELECT d.space_id IS NOT NULL,
		       %s,
		       COALESCE((SELECT km.role FROM knowledge_space_members km
		                 WHERE km.space_id = d.space_id AND km.user_id = $3::uuid), ''),
		       d.created_by IS NOT NULL AND d.created_by = $3::uuid
		FROM documents d
		WHERE d.id = $1 AND d.org_id = $2 AND %s`,
		DocReadPredicate("d", 3), deleted)
	var a DocAccess
	err := s.pg.Pool.QueryRow(ctx, q, docID, orgID, UserOrNil(userID)).Scan(&a.InSpace, &a.Readable, &a.SpaceRole, &a.IsCreator)
	if errors.Is(err, pgx.ErrNoRows) {
		return DocAccess{}, nil
	}
	if err != nil {
		return DocAccess{}, fmt.Errorf("spaces: document access: %w", err)
	}
	a.Found, a.Trashed = true, trashed
	if a.Readable {
		a.Writable, a.Deletable = WriteRule(workspaceRole, manager, a.InSpace, a.SpaceRole, a.IsCreator)
	}
	return a, nil
}
