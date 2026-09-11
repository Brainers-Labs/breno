package contextbridge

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

func TestStatusValidation(t *testing.T) {
	if !IsValidStatus("pending") {
		t.Fatal("pending valid")
	}
	if IsValidStatus("bogus") {
		t.Fatal("bogus invalid")
	}
}

func TestEnforcerAllowedToBridge(t *testing.T) {
	src := mustUUID()
	tgt := mustUUID()
	actor := mustUUID()
	members := map[string]bool{
		actor.String() + ":" + src.String(): true,
		actor.String() + ":" + tgt.String(): true,
	}
	svc, _ := setupService(members, nil, nil, nil)
	if err := svc.AllowedToBridge(context.Background(), actor, src, tgt); err != nil {
		t.Fatal(err)
	}
	if err := svc.AllowedToBridge(context.Background(), actor, src, src); err != ErrSameWorkspace {
		t.Fatalf("want same workspace, got %v", err)
	}
}

func TestServiceGetList(t *testing.T) {
	src := mustUUID()
	tgt := mustUUID()
	actor := mustUUID()
	members := map[string]bool{
		actor.String() + ":" + src.String(): true,
		actor.String() + ":" + tgt.String(): true,
	}
	svc, _ := setupService(members, nil, nil, nil)
	b, _ := svc.RequestBridge(context.Background(), src, tgt, actor, "r")
	got, err := svc.Get(context.Background(), b.ID)
	if err != nil || got.ID != b.ID {
		t.Fatalf("get %v %v", got, err)
	}
	list, _ := svc.List(context.Background(), actor)
	if len(list) != 1 {
		t.Fatalf("list %d", len(list))
	}
}

func TestServiceDenyBridge(t *testing.T) {
	src := mustUUID()
	tgt := mustUUID()
	actor := mustUUID()
	members := map[string]bool{
		actor.String() + ":" + src.String(): true,
		actor.String() + ":" + tgt.String(): true,
	}
	svc, _ := setupService(members, nil, nil, nil)
	b, _ := svc.RequestBridge(context.Background(), src, tgt, actor, "r")
	denied, err := svc.DenyBridge(context.Background(), b.ID, actor)
	if err != nil {
		t.Fatal(err)
	}
	if denied.Status != StatusDenied {
		t.Fatalf("want denied got %s", denied.Status)
	}
	// already decided
	if _, err := svc.ConfirmBridge(context.Background(), b.ID, actor); err != ErrAlreadyDecided {
		t.Fatalf("want already decided got %v", err)
	}
}

func TestHandlerUnauthorized(t *testing.T) {
	svc, _ := setupService(map[string]bool{}, nil, nil, nil)
	h := NewHandler(svc)
	r := chi.NewRouter()
	h.RegisterRoutes(r)
	req := httptest.NewRequest(http.MethodPost, "/request", bytes.NewReader([]byte(`{}`)))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("want 401 got %d", w.Code)
	}
}

func TestHandlerGetAndList(t *testing.T) {
	src := mustUUID()
	tgt := mustUUID()
	actor := mustUUID()
	members := map[string]bool{
		actor.String() + ":" + src.String(): true,
		actor.String() + ":" + tgt.String(): true,
	}
	svc, _ := setupService(members, nil, nil, nil)
	h := NewHandler(svc)
	r := chi.NewRouter()
	h.RegisterRoutes(r)
	b, _ := svc.RequestBridge(context.Background(), src, tgt, actor, "r")

	// get by id
	req := httptest.NewRequest(http.MethodGet, "/"+b.ID.String(), nil)
	req = req.WithContext(authCtx(actor))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("get want 200 got %d %s", w.Code, w.Body.String())
	}
	// list
	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2 = req2.WithContext(authCtx(actor))
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("list want 200 got %d", w2.Code)
	}
}

func TestHandlerDeny(t *testing.T) {
	src := mustUUID()
	tgt := mustUUID()
	actor := mustUUID()
	members := map[string]bool{
		actor.String() + ":" + src.String(): true,
		actor.String() + ":" + tgt.String(): true,
	}
	svc, _ := setupService(members, nil, nil, nil)
	h := NewHandler(svc)
	r := chi.NewRouter()
	h.RegisterRoutes(r)
	b, _ := svc.RequestBridge(context.Background(), src, tgt, actor, "r")
	req := httptest.NewRequest(http.MethodPost, "/"+b.ID.String()+"/deny", nil)
	req = req.WithContext(authCtx(actor))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("deny want 200 got %d %s", w.Code, w.Body.String())
	}
}

func TestHandlerInvalidIDs(t *testing.T) {
	svc, _ := setupService(map[string]bool{}, nil, nil, nil)
	h := NewHandler(svc)
	r := chi.NewRouter()
	h.RegisterRoutes(r)
	actor := mustUUID()
	cases := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/invalid/confirm"},
		{http.MethodPost, "/invalid/retrieve"},
		{http.MethodGet, "/invalid"},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, c.path, nil)
		req = req.WithContext(authCtx(actor))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("path %s want 400 got %d", c.path, w.Code)
		}
	}
}

func TestHandlerDetectNoAcme(t *testing.T) {
	svc, _ := setupService(map[string]bool{}, nil, nil, nil)
	h := NewHandler(svc)
	r := chi.NewRouter()
	h.RegisterRoutes(r)
	body, _ := json.Marshal(map[string]string{"content": "hello world"})
	req := httptest.NewRequest(http.MethodPost, "/detect", bytes.NewReader(body))
	req = req.WithContext(authCtx(mustUUID()))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var resp map[string]any
	decodeResponseData(t, w.Body.Bytes(), &resp)
	if resp["found"] != false {
		t.Fatalf("want false got %v", resp)
	}
}

func TestServiceRequestMissingArgs(t *testing.T) {
	svc, _ := setupService(map[string]bool{}, nil, nil, nil)
	if _, err := svc.RequestBridge(context.Background(), uuid.Nil, uuid.New(), uuid.New(), ""); err == nil {
		t.Fatal("want error for nil source")
	}
	if _, err := svc.ConfirmBridge(context.Background(), uuid.Nil, uuid.New()); err == nil {
		t.Fatal("want error for nil id")
	}
}

func TestWireCreation(t *testing.T) {
	// ensure Wire compiles with nils - just check not panic
	// we cannot create pg client without DB, but Wire handles nil log
	svc := NewService(newMemRepo(), &fakeMembership{members: map[string]bool{}}, nil, nil, nil, nil)
	if svc == nil {
		t.Fatal("svc nil")
	}
	h := NewHandler(svc)
	if h == nil {
		t.Fatal("handler nil")
	}
}

func TestRoleIDsFromNil(t *testing.T) {
	if got := roleIDsFromContext(nil); got != nil {
		t.Fatalf("want nil got %v", got)
	}
	if got := roleIDsFromContext(&types.RequestContext{}); got != nil {
		t.Fatalf("want nil for empty identity got %v", got)
	}
	// with roles
	id := mustUUID()
	ctx := &types.RequestContext{Identity: &types.Identity{Roles: []types.Role{{ID: id}}}}
	ids := roleIDsFromContext(ctx)
	if len(ids) != 1 || ids[0] != id {
		t.Fatalf("want 1 id got %v", ids)
	}
}
