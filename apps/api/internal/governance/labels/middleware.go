package labels

import (
	"net/http"

	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

// RequireLabel returns middleware that checks sensitivity grant in addition to
// authentication (complement to middleware.RequirePermission, not replacement).
// Sensitivity is read from the resolved resource; for generic gate use
// sensitivity param explicitly.
func RequireLabel(enforcer *Enforcer, sensitivity string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reqCtx := types.FromContext(r.Context())
			if reqCtx == nil || reqCtx.Identity == nil {
				response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated identity required", nil)
				return
			}
			wsID := reqCtx.Identity.OrganizationID
			if wsID == uuid.Nil {
				response.Error(w, http.StatusForbidden, "FORBIDDEN", "workspace context missing", nil)
				return
			}
			var roleIDs []uuid.UUID
			for _, ro := range reqCtx.Identity.Roles {
				if ro.ID != uuid.Nil {
					roleIDs = append(roleIDs, ro.ID)
				}
			}
			if err := enforcer.EnforceRead(r.Context(), wsID, reqCtx.Identity.UserID, roleIDs, sensitivity); err != nil {
				response.Error(w, http.StatusForbidden, "FORBIDDEN", err.Error(), nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
