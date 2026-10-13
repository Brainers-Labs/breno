package http

import (
	"context"
	"net/http"

	"company-brain/api/internal/application/knowledgeapi"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/shared/response"
	"github.com/google/uuid"
)

// OverviewReader is knowledgeapi.Service's Home view.
type OverviewReader interface {
	Overview(ctx context.Context, caller access.Caller) (*knowledgeapi.Overview, error)
}

// RoleResolver resolves a member's roles for the shared read rule.
type RoleResolver interface {
	ResolveRoles(ctx context.Context, orgID, userID uuid.UUID) ([]uuid.UUID, error)
}

// OverviewHandler serves GET /knowledge/overview: the Home figures for the
// signed-in member, computed under the same read rule as every other read.
type OverviewHandler struct {
	reader OverviewReader
	roles  RoleResolver
}

func NewOverviewHandler(reader OverviewReader, roles RoleResolver) *OverviewHandler {
	return &OverviewHandler{reader: reader, roles: roles}
}

func (h *OverviewHandler) Get(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	userID := userIDFromRequest(r)
	if !ok || userID == "" {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	caller := access.Caller{OrgID: orgID, UserID: userID}
	orgUUID, oerr := uuid.Parse(orgID)
	userUUID, uerr := uuid.Parse(userID)
	if oerr == nil && uerr == nil && h.roles != nil {
		ids, err := h.roles.ResolveRoles(r.Context(), orgUUID, userUUID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not check access", nil)
			return
		}
		caller.RoleIDs = access.RoleStrings(ids)
	}
	ov, err := h.reader.Overview(r.Context(), caller)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not load the overview", nil)
		return
	}
	response.JSON(w, http.StatusOK, ov, nil)
}
