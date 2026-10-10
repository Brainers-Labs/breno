package labels

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// denyAll stands in for RequirePermission("governance","manage") when the
// caller lacks it.
func denyAll(http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	})
}

func TestRegisterRoutes_WritesRequireManage(t *testing.T) {
	r := chi.NewRouter()
	NewHandler(NewService(newFakeRepo())).RegisterRoutes(r, denyAll)
	ctx := ctxWithIdentity(uuid.New(), uuid.New())

	writes := []struct{ method, path string }{
		{http.MethodPost, "/"},
		{http.MethodDelete, "/" + uuid.NewString()},
		{http.MethodPost, "/grants"},
		{http.MethodDelete, "/grants/" + uuid.NewString()},
	}
	for _, wr := range writes {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(wr.method, wr.path, bytes.NewReader([]byte(`{}`))).WithContext(ctx))
		if w.Code != http.StatusForbidden {
			t.Errorf("%s %s without manage: status %d, want 403", wr.method, wr.path, w.Code)
		}
	}

	for _, path := range []string{"/", "/grants"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
		if w.Code != http.StatusOK {
			t.Errorf("GET %s: status %d, want 200 for any member", path, w.Code)
		}
	}
}

func TestDeleteAndRevoke_AreWorkspaceScoped(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	owner := uuid.New()
	lbl, err := svc.CreateLabel(context.Background(), owner, "Board", SensitivityRestricted, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	g, err := svc.GrantToUser(context.Background(), owner, lbl.ID, uuid.New(), nil)
	if err != nil {
		t.Fatal(err)
	}

	other := uuid.New()
	_ = svc.RevokeGrant(context.Background(), other, g.ID)
	_ = svc.DeleteLabel(context.Background(), other, lbl.ID)

	if _, ok := repo.grants[g.ID]; !ok {
		t.Error("another workspace revoked this workspace's grant")
	}
	if _, ok := repo.labels[lbl.ID]; !ok {
		t.Error("another workspace deleted this workspace's label")
	}
}
