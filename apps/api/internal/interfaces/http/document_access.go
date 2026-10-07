package http

import (
	"net/http"
	"strings"

	"company-brain/api/internal/application/spaces"
	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// DocAccessLevel is what a route does to the document named in its path.
type DocAccessLevel int

const (
	// DocRead: the caller must be able to read the document.
	DocRead DocAccessLevel = iota
	// DocWrite: rename/content/tags/space/share/link (spaces.WriteRule).
	DocWrite
	// DocDelete: delete the document (spaces.WriteRule).
	DocDelete
)

// workspaceRole is the caller's membership role in the active workspace.
func workspaceRole(r *http.Request) string {
	rc := types.FromContext(r.Context())
	if rc == nil || rc.Identity == nil || len(rc.Identity.Roles) == 0 {
		return ""
	}
	return strings.ToLower(rc.Identity.Roles[0].Name)
}

// RequireDocAccess guards a /documents/{param}/... route: 404 when the
// document is missing or unreadable (existence is not leaked), the
// sensitivity gate's 403 when its label is above the caller's clearance, and
// 403 FORBIDDEN when the caller may read but not change/delete it.
func (h *DocumentHandler) RequireDocAccess(param string, level DocAccessLevel) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			orgID, ok := orgFromRequest(r)
			if !ok {
				response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
				return
			}
			id := chi.URLParam(r, param)
			if _, err := uuid.Parse(id); err != nil {
				response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
				return
			}
			doc, err := h.docRepo.GetByIDForOrg(r.Context(), id, orgID)
			if err != nil || doc == nil {
				response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
				return
			}
			role, manager := workspaceRole(r), isOrgAdmin(r)
			access := spaces.DocAccess{Found: true, Readable: true}
			if h.spaces != nil {
				access, err = h.spaces.DocumentAccess(r.Context(), orgID, id, userIDFromRequest(r), role, manager)
				if err != nil {
					response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not check access", nil)
					return
				}
			} else {
				access = fallbackDocAccess(r, doc, role, manager)
			}
			if !access.Found || !access.Readable {
				response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
				return
			}
			if !h.enforceDocumentSensitivity(w, r, doc) {
				return
			}
			switch {
			case level == DocWrite && !access.Writable:
				response.Error(w, http.StatusForbidden, "FORBIDDEN", docWriteDenial(access), nil)
				return
			case level == DocDelete && !access.Deletable:
				response.Error(w, http.StatusForbidden, "FORBIDDEN", docDeleteDenial(access), nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// fallbackDocAccess is DocAccess without the spaces service (tests and
// minimal deployments): every document is in the commons, and the private
// rule still holds.
func fallbackDocAccess(r *http.Request, doc *entities.Document, role string, manager bool) spaces.DocAccess {
	a := spaces.DocAccess{Found: true, IsCreator: isDocCreator(r, doc)}
	a.Readable = doc.Visibility != "private" || a.IsCreator
	if a.Readable {
		a.Writable, a.Deletable = spaces.WriteRule(role, manager, false, "", a.IsCreator)
	}
	return a
}

// isDocCreator reports whether the caller created doc.
func isDocCreator(r *http.Request, doc *entities.Document) bool {
	if doc == nil || doc.CreatedBy == nil {
		return false
	}
	u := userIDFromRequest(r)
	return u != "" && u != uuid.Nil.String() && strings.EqualFold(*doc.CreatedBy, u)
}

func docWriteDenial(a spaces.DocAccess) string {
	if a.InSpace {
		return "Only this space's owners and contributors, or workspace admins, can change this item"
	}
	return "Viewers can't change items in this workspace"
}

func docDeleteDenial(a spaces.DocAccess) string {
	if a.InSpace {
		return "Only this space's owners and contributors, the item's owner, or workspace admins, can delete this item"
	}
	return "Only the item's owner or workspace owners and admins can delete items outside a space"
}
