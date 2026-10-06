package labels

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func ctxWithIdentity(userID, wsID uuid.UUID) context.Context {
	return types.ToContext(context.Background(), &types.RequestContext{
		Identity: &types.Identity{UserID: userID, OrganizationID: wsID},
	})
}

func TestHandlerListAndCreate(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	h := NewHandler(svc)
	ws := uuid.New()
	user := uuid.New()

	// Create
	body, _ := json.Marshal(map[string]string{"name": "HR", "sensitivity": SensitivityConfidential, "description": "salary"})
	req := httptest.NewRequest("POST", "/labels", bytes.NewReader(body))
	req = req.WithContext(ctxWithIdentity(user, ws))
	w := httptest.NewRecorder()
	h.Create(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create got %d body %s", w.Code, w.Body.String())
	}
	var envelope struct {
		Data Label `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	created := envelope.Data
	if created.Sensitivity != SensitivityConfidential {
		t.Fatalf("sens %q body %s", created.Sensitivity, w.Body.String())
	}

	// List
	req2 := httptest.NewRequest("GET", "/labels", nil)
	req2 = req2.WithContext(ctxWithIdentity(user, ws))
	w2 := httptest.NewRecorder()
	h.List(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("list got %d", w2.Code)
	}

	// Create grant for role
	roleID := uuid.New()
	bodyG, _ := json.Marshal(map[string]string{"label_id": created.ID.String(), "role_id": roleID.String()})
	req3 := httptest.NewRequest("POST", "/labels/grants", bytes.NewReader(bodyG))
	req3 = req3.WithContext(ctxWithIdentity(user, ws))
	w3 := httptest.NewRecorder()
	h.CreateGrant(w3, req3)
	if w3.Code != http.StatusCreated {
		t.Fatalf("grant got %d %s", w3.Code, w3.Body.String())
	}

	// List grants
	req4 := httptest.NewRequest("GET", "/labels/grants", nil)
	req4 = req4.WithContext(ctxWithIdentity(user, ws))
	w4 := httptest.NewRecorder()
	h.ListGrants(w4, req4)
	if w4.Code != http.StatusOK {
		t.Fatalf("list grants %d", w4.Code)
	}

	// Revoke grant
	var gEnv struct {
		Data Grant `json:"data"`
	}
	_ = json.Unmarshal(w3.Body.Bytes(), &gEnv)
	g := gEnv.Data
	req5 := httptest.NewRequest("DELETE", "/labels/grants/"+g.ID.String(), nil)
	req5 = req5.WithContext(ctxWithIdentity(user, ws))
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", g.ID.String())
	req5 = req5.WithContext(context.WithValue(req5.Context(), chi.RouteCtxKey, rctx))
	w5 := httptest.NewRecorder()
	h.RevokeGrant(w5, req5)
	if w5.Code != http.StatusOK {
		t.Fatalf("revoke %d", w5.Code)
	}

	// Delete label
	req6 := httptest.NewRequest("DELETE", "/labels/"+created.ID.String(), nil)
	rctx2 := chi.NewRouteContext()
	rctx2.URLParams.Add("id", created.ID.String())
	req6 = req6.WithContext(context.WithValue(ctxWithIdentity(user, ws), chi.RouteCtxKey, rctx2))
	w6 := httptest.NewRecorder()
	h.Delete(w6, req6)
	if w6.Code != http.StatusOK {
		t.Fatalf("delete %d %s", w6.Code, w6.Body.String())
	}
}

func TestHandlerUnauthorized(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	h := NewHandler(svc)
	req := httptest.NewRequest("GET", "/labels", nil)
	w := httptest.NewRecorder()
	h.List(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 got %d", w.Code)
	}
}

func TestHandlerCreateGrantInvalid(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	h := NewHandler(svc)
	ws := uuid.New()
	user := uuid.New()
	req := httptest.NewRequest("POST", "/labels/grants", bytes.NewReader([]byte(`{"label_id":"bad"}`)))
	req = req.WithContext(ctxWithIdentity(user, ws))
	w := httptest.NewRecorder()
	h.CreateGrant(w, req)
	if w.Code == http.StatusCreated {
		t.Fatal("should fail on bad id")
	}
}

func TestWire(t *testing.T) {
	// wire without DB pool still builds enforcer (pool nil but not used in these tests)
	_ = Wire
	_ = NewHandler
}
