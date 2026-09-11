package labels

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

func TestRequireLabelMiddleware(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	enf := NewEnforcer(svc, nil)
	ws := uuid.New()
	hrRole := uuid.New()
	hrUser := uuid.New()
	lbl, _ := svc.CreateLabel(context.Background(), ws, "HR", SensitivityConfidential, "", nil)
	_, _ = svc.GrantToRole(context.Background(), ws, lbl.ID, hrRole, nil)

	handler := RequireLabel(enf, SensitivityConfidential)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte("ok"))
	}))

	// HR passes
	req := httptest.NewRequest("GET", "/", nil)
	req = req.WithContext(ctxWithIdentity(hrUser, ws))
	reqCtx := types.FromContext(req.Context())
	reqCtx.Identity.Roles = []types.Role{{ID: hrRole, Name: "HR"}}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("HR should pass, got %d", w.Code)
	}

	// staff fails
	staff := uuid.New()
	req2 := httptest.NewRequest("GET", "/", nil)
	req2 = req2.WithContext(ctxWithIdentity(staff, ws))
	w2 := httptest.NewRecorder()
	handler.ServeHTTP(w2, req2)
	if w2.Code != http.StatusForbidden {
		t.Fatalf("staff should get 403, got %d", w2.Code)
	}

	// unauth fails
	req3 := httptest.NewRequest("GET", "/", nil)
	w3 := httptest.NewRecorder()
	handler.ServeHTTP(w3, req3)
	if w3.Code != http.StatusUnauthorized {
		t.Fatalf("unauth should 401, got %d", w3.Code)
	}
}

func reqWithCtx(ws, user uuid.UUID) *http.Request {
	r := httptest.NewRequest("GET", "/", nil)
	return r.WithContext(ctxWithIdentity(user, ws))
}
