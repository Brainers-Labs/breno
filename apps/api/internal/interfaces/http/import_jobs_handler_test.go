package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/shared/types"

	"github.com/google/uuid"
)

func TestPortabilityImportHandlers_UnavailableAndUnauthorized(t *testing.T) {
	h := NewPortabilityHandler(nil)
	orgID, userID := uuid.New(), uuid.New()

	withIdentity := func() *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/knowledge/imports", nil)
		return r.WithContext(types.ToContext(r.Context(), &types.RequestContext{
			Identity: &types.Identity{UserID: userID, OrganizationID: orgID, Roles: []types.Role{{Name: "member"}}},
		}))
	}

	cases := []struct {
		name string
		fn   func(http.ResponseWriter, *http.Request)
	}{
		{"create", h.CreateImport},
		{"list", h.ListImports},
		{"get", h.GetImport},
		{"delete", h.DeleteImport},
	}
	for _, tc := range cases {
		t.Run(tc.name+"_unauthorized", func(t *testing.T) {
			rec := httptest.NewRecorder()
			tc.fn(rec, httptest.NewRequest(http.MethodGet, "/knowledge/imports", nil))
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
		})
		t.Run(tc.name+"_unavailable", func(t *testing.T) {
			rec := httptest.NewRecorder()
			tc.fn(rec, withIdentity())
			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("status = %d, want 503: %s", rec.Code, rec.Body)
			}
		})
	}

	// The no-op audit path must be safe when no sink is wired.
	h.auditImport(withIdentity(), "import.created", uuid.NewString(), map[string]any{"x": "y"})
}
