package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/connector/providers"
	"company-brain/api/internal/shared/types"
	"company-brain/api/internal/workspace"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestRequestActionValidationExtra(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Type: workspace.TypeOrganization}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	svc, _, _ := setupService(members, wsMap, false, nil, nil)
	_, err := svc.RequestAction(context.Background(), workspace.Workspace{}, actor, nil, "slack", "slack_post", json.RawMessage(`{"text":"hi"}`))
	if err != ErrMissingWorkspace {
		t.Fatalf("want ErrMissingWorkspace got %v", err)
	}
	_, err = svc.RequestAction(context.Background(), ws, uuid.Nil, nil, "slack", "slack_post", json.RawMessage(`{"text":"hi"}`))
	if err != ErrMissingActor {
		t.Fatalf("want ErrMissingActor got %v", err)
	}
	_, err = svc.RequestAction(context.Background(), ws, actor, nil, "", "slack_post", json.RawMessage(`{"text":"hi"}`))
	if err == nil {
		t.Fatal("want error for empty connector")
	}
	other := mustUUID()
	_, err = svc.RequestAction(context.Background(), ws, other, nil, "slack", "slack_post", json.RawMessage(`{"text":"hi"}`))
	if err != ErrNotMember {
		t.Fatalf("want ErrNotMember got %v", err)
	}
}

func TestConfirmAlreadyDecidedExtra(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Type: workspace.TypeOrganization}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	svc, _, _ := setupService(members, wsMap, false, nil, nil)
	a, _ := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", json.RawMessage(`{"text":"hi"}`))
	_, _ = svc.ConfirmAction(context.Background(), a.ID, actor)
	_, err := svc.ConfirmAction(context.Background(), a.ID, actor)
	if err != ErrAlreadyDecided {
		t.Fatalf("want ErrAlreadyDecided got %v", err)
	}
}

func TestExecuteNotOwnerAndMissingExecutor(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	other := mustUUID()
	ws := workspace.Workspace{ID: orgID, Type: workspace.TypeOrganization}
	members := map[string]bool{
		actor.String() + ":" + orgID.String(): true,
		other.String() + ":" + orgID.String(): true,
	}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	svc, _, _ := setupService(members, wsMap, false, nil, nil)
	a, _ := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", json.RawMessage(`{"text":"hi"}`))
	_, _ = svc.ConfirmAction(context.Background(), a.ID, actor)
	_, _, err := svc.ExecuteAction(context.Background(), a.ID, other, nil)
	if err != ErrNotOwner {
		t.Fatalf("want ErrNotOwner got %v", err)
	}
	_, _, err = svc.ExecuteAction(context.Background(), a.ID, actor, nil)
	if err == nil {
		t.Fatal("want error for missing executor")
	}
}

func TestExecuteUnsupportedAction(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Type: workspace.TypeOrganization}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	svc, _, _ := setupService(members, wsMap, false, nil, nil)
	svc.RegisterExecutor("slack", &fakeExecutor{supports: false})
	a, _ := svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", json.RawMessage(`{"text":"hi"}`))
	_, _ = svc.ConfirmAction(context.Background(), a.ID, actor)
	_, _, err := svc.ExecuteAction(context.Background(), a.ID, actor, nil)
	if err == nil {
		t.Fatal("want unsupported error")
	}
}

func TestServiceGetListExtra(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Type: workspace.TypeOrganization}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	svc, _, _ := setupService(members, wsMap, false, nil, nil)
	_, err := svc.Get(context.Background(), uuid.Nil)
	if err == nil {
		t.Fatal("want error for nil id")
	}
	_, err = svc.ListByWorkspace(context.Background(), uuid.Nil)
	if err == nil {
		t.Fatal("want error for nil workspace")
	}
	_, _ = svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", json.RawMessage(`{"text":"hi"}`))
	_, _ = svc.RequestAction(context.Background(), ws, actor, nil, "slack", "slack_post", json.RawMessage(`{"text":"hi2"}`))
	list, err := svc.ListByWorkspace(context.Background(), orgID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("want 2 got %d", len(list))
	}
}

func TestHandlerInvalidWorkspaceID(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Type: workspace.TypeOrganization}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	svc, _, _ := setupService(members, wsMap, false, nil, nil)
	h := NewHandler(svc, nil)
	body := fmt.Sprintf(`{"workspace_id":"invalid-uuid","connector_key":"slack","action":"slack_post","payload":{"text":"hi"}}`)
	req := httptest.NewRequest(http.MethodPost, "/actions/request", jsonBody(body))
	req = withActor(req, actor, orgID)
	w := httptest.NewRecorder()
	h.Request(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("want 400 got %d %s", w.Code, w.Body.String())
	}
}

func TestHandlerInvalidConfirmID(t *testing.T) {
	orgID := mustUUID()
	actor := mustUUID()
	ws := workspace.Workspace{ID: orgID, Type: workspace.TypeOrganization}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	svc, _, _ := setupService(members, wsMap, false, nil, nil)
	h := NewHandler(svc, nil)
	req := httptest.NewRequest(http.MethodPost, "/actions/invalid/confirm", nil)
	req = withActor(req, actor, orgID)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "invalid")
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)
	w := httptest.NewRecorder()
	h.Confirm(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("want 400 got %d %s", w.Code, w.Body.String())
	}
}

func TestSlackProviderActions(t *testing.T) {
	p := providers.NewSlackProvider()
	if !p.SupportsAction("slack_post") {
		t.Fatal("should support slack_post")
	}
	if p.SupportsAction("other") {
		t.Fatal("should not support other")
	}
	ws := mustUUID()
	actor := mustUUID()
	res, err := p.ExecuteAction(context.Background(), ws, actor, "slack_post", json.RawMessage(`{"text":"hello","channel":"#general"}`))
	if err != nil {
		t.Fatalf("stub should succeed: %v", err)
	}
	if !contains(string(res), "stub") {
		t.Fatalf("stub result missing %s", string(res))
	}
	_, err = p.ExecuteAction(context.Background(), ws, actor, "unknown", json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("want error for unsupported")
	}
	_, err = p.ExecuteAction(context.Background(), ws, actor, "slack_post", json.RawMessage(`{"channel":"#general"}`))
	if err == nil {
		t.Fatal("want error for missing text")
	}
	_, err = p.ExecuteAction(context.Background(), ws, actor, "slack_post", json.RawMessage(`{invalid}`))
	if err == nil {
		t.Fatal("want error for invalid payload")
	}
}

func jsonBody(s string) *jsonReader2 {
	return &jsonReader2{s: s}
}

type jsonReader2 struct{ s string; done bool }

func (r *jsonReader2) Read(p []byte) (int, error) {
	if r.done {
		return 0, fmt.Errorf("EOF")
	}
	n := copy(p, r.s)
	r.done = true
	return n, nil
}
func (r *jsonReader2) Close() error { return nil }

func withActor(req *http.Request, actor, orgID uuid.UUID) *http.Request {
	rc := &types.RequestContext{Identity: &types.Identity{UserID: actor, OrganizationID: orgID}}
	return req.WithContext(types.ToContext(req.Context(), rc))
}
