package actions

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/shared/types"
	"company-brain/api/internal/workspace"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestHandlerRequestConfirmExecute(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Name: "org"}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	svc, _, _ := setupService(members, wsMap, false, nil, nil)
	svc.RegisterExecutor("slack", &fakeExecutor{supports: true, result: json.RawMessage(`{"ok":true}`)})
	h2 := NewHandler(svc, nil)

	// request
	req := httptest.NewRequest(http.MethodPost, "/actions/request", bytes.NewBufferString(`{"workspace_id":"`+orgID.String()+`","connector_key":"slack","action":"slack_post","payload":{"text":"Proposal ready"}}`))
	req.Header.Set("Content-Type", "application/json")
	rc := &types.RequestContext{Identity: &types.Identity{UserID: actor, OrganizationID: orgID}}
	req = req.WithContext(types.ToContext(req.Context(), rc))
	w := httptest.NewRecorder()
	h2.Request(w, req)
	if w.Code != http.StatusAccepted {
		t.Fatalf("request got %d body %s", w.Code, w.Body.String())
	}
	var resp struct {
		Success bool   `json:"success"`
		Data    Action `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	created := resp.Data

	// confirm via direct handler with chi param
	req2 := httptest.NewRequest(http.MethodPost, "/actions/"+created.ID.String()+"/confirm", nil)
	rc2 := &types.RequestContext{Identity: &types.Identity{UserID: actor, OrganizationID: orgID}}
	ctx2 := types.ToContext(req2.Context(), rc2)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", created.ID.String())
	ctx2 = context.WithValue(ctx2, chi.RouteCtxKey, rctx)
	req2 = req2.WithContext(ctx2)
	w2 := httptest.NewRecorder()
	h2.Confirm(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("confirm got %d %s", w2.Code, w2.Body.String())
	}

	// execute
	req3 := httptest.NewRequest(http.MethodPost, "/actions/"+created.ID.String()+"/execute", nil)
	rc3 := &types.RequestContext{Identity: &types.Identity{UserID: actor, OrganizationID: orgID}}
	ctx3 := types.ToContext(req3.Context(), rc3)
	rctx3 := chi.NewRouteContext()
	rctx3.URLParams.Add("id", created.ID.String())
	ctx3 = context.WithValue(ctx3, chi.RouteCtxKey, rctx3)
	req3 = req3.WithContext(ctx3)
	w3 := httptest.NewRecorder()
	h2.Execute(w3, req3)
	if w3.Code != http.StatusOK {
		t.Fatalf("execute got %d %s", w3.Code, w3.Body.String())
	}

	// unauth
	reqUnauth := httptest.NewRequest(http.MethodPost, "/actions/request", bytes.NewBufferString(`{}`))
	wUnauth := httptest.NewRecorder()
	h2.Request(wUnauth, reqUnauth)
	if wUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauth want 401 got %d", wUnauth.Code)
	}
}

func TestHandlerGetAndList(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Name: "org"}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	svc, _, _ := setupService(members, wsMap, false, nil, nil)
	svc.RegisterExecutor("slack", &fakeExecutor{supports: true})
	h := NewHandler(svc, nil)
	rc := &types.RequestContext{Identity: &types.Identity{UserID: actor, OrganizationID: orgID}}
	// create one action via service
	a, _ := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", json.RawMessage(`{"text":"hi"}`))
	// Get
	getAs := func(orgID uuid.UUID) int {
		req := httptest.NewRequest(http.MethodGet, "/actions/"+a.ID.String(), nil)
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add("id", a.ID.String())
		ctx := context.WithValue(types.ToContext(context.Background(), &types.RequestContext{Identity: &types.Identity{UserID: actor, OrganizationID: orgID}}), chi.RouteCtxKey, rctx)
		w := httptest.NewRecorder()
		h.Get(w, req.WithContext(ctx))
		return w.Code
	}
	if code := getAs(orgID); code != http.StatusOK {
		t.Fatalf("get got %d", code)
	}
	// Another workspace can't read it by id.
	if code := getAs(mustUUID()); code != http.StatusNotFound {
		t.Fatalf("cross-workspace get got %d, want 404", code)
	}
	// List
	req2 := httptest.NewRequest(http.MethodGet, "/actions?workspace_id="+orgID.String(), nil)
	req2 = req2.WithContext(types.ToContext(req2.Context(), rc))
	w2 := httptest.NewRecorder()
	h.List(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("list got %d %s", w2.Code, w2.Body.String())
	}
	// invalid id
	req3 := httptest.NewRequest(http.MethodGet, "/actions/invalid", nil)
	rctx3 := chi.NewRouteContext()
	rctx3.URLParams.Add("id", "invalid")
	req3 = req3.WithContext(context.WithValue(types.ToContext(context.Background(), rc), chi.RouteCtxKey, rctx3))
	w3 := httptest.NewRecorder()
	h.Get(w3, req3)
	if w3.Code != http.StatusBadRequest {
		t.Fatalf("invalid id want 400 got %d", w3.Code)
	}
}

func TestHandlerAuthRequired(t *testing.T) {
	orgID := mustUUID()
	ws := workspace.Workspace{ID: orgID, Name: "org"}
	members := map[string]bool{}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	svc, _, _ := setupService(members, wsMap, false, nil, nil)
	h := NewHandler(svc, nil)
	cases := []struct {
		fn   func(http.ResponseWriter, *http.Request)
		path string
	}{
		{h.Confirm, "/actions/123/confirm"},
		{h.Execute, "/actions/123/execute"},
		{h.List, "/actions"},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodPost, c.path, nil)
		w := httptest.NewRecorder()
		c.fn(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s want 401 got %d", c.path, w.Code)
		}
	}
}

func TestHandlerDeny(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Name: "org"}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	svc, _, _ := setupService(members, wsMap, false, nil, nil)
	h := NewHandler(svc, nil)

	a, err := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", json.RawMessage(`{"text":"hello"}`))
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/actions/"+a.ID.String()+"/deny", nil)
	rc := &types.RequestContext{Identity: &types.Identity{UserID: actor, OrganizationID: orgID}}
	ctx := types.ToContext(req.Context(), rc)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", a.ID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)
	w := httptest.NewRecorder()
	h.Deny(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("deny got %d %s", w.Code, w.Body.String())
	}

	var resp struct {
		Success bool   `json:"success"`
		Data    Action `json:"data"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Data.Status != StatusDenied {
		t.Fatalf("expected StatusDenied, got %v", resp.Data.Status)
	}
}

func TestListRejectsOtherWorkspace(t *testing.T) {
	wsID := mustUUID()
	actor := mustUUID()
	h := NewHandler(&Service{}, nil)
	req := httptest.NewRequest("GET", "/?workspace_id="+mustUUID().String(), nil)
	req = req.WithContext(types.ToContext(req.Context(), &types.RequestContext{
		Identity: &types.Identity{UserID: actor, OrganizationID: wsID},
	}))
	w := httptest.NewRecorder()
	h.List(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("listing another workspace's actions: status %d, want 403", w.Code)
	}
}
