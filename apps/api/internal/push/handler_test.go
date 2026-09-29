package push

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/shared/types"

	"github.com/go-chi/chi/v5"
)

func TestHandlerRegister_Unauthorized(t *testing.T) {
	h := NewHandler(setupPush(t).svc)
	body, _ := json.Marshal(registerRequest{Platform: "ios", Token: "t1"})
	req := httptest.NewRequest("POST", "/devices", bytes.NewReader(body))
	w := httptest.NewRecorder()
	h.Register(w, req)
	if w.Code != 401 {
		t.Fatalf("expected 401, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandlerRegister_InvalidPlatform(t *testing.T) {
	e := setupPush(t)
	h := NewHandler(e.svc)
	body, _ := json.Marshal(registerRequest{Platform: "windows-phone", Token: "t1"})
	req := httptest.NewRequest("POST", "/devices", bytes.NewReader(body))
	req = req.WithContext(types.ToContext(req.Context(), &types.RequestContext{Identity: &types.Identity{UserID: e.owner}}))
	w := httptest.NewRecorder()
	h.Register(w, req)
	if w.Code != 400 {
		t.Fatalf("expected 400 for an invalid platform, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandlerRegister_MissingToken(t *testing.T) {
	e := setupPush(t)
	h := NewHandler(e.svc)
	body, _ := json.Marshal(registerRequest{Platform: "ios", Token: ""})
	req := httptest.NewRequest("POST", "/devices", bytes.NewReader(body))
	req = req.WithContext(types.ToContext(req.Context(), &types.RequestContext{Identity: &types.Identity{UserID: e.owner}}))
	w := httptest.NewRecorder()
	h.Register(w, req)
	if w.Code != 400 {
		t.Fatalf("expected 400 for a missing token, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandlerRegisterThenUnregister(t *testing.T) {
	e := setupPush(t)
	h := NewHandler(e.svc)
	identity := &types.RequestContext{Identity: &types.Identity{UserID: e.owner}}

	body, _ := json.Marshal(registerRequest{Platform: "ios", Token: "handler-tok-1"})
	req := httptest.NewRequest("POST", "/devices", bytes.NewReader(body))
	req = req.WithContext(types.ToContext(req.Context(), identity))
	w := httptest.NewRecorder()
	h.Register(w, req)
	if w.Code != 200 {
		t.Fatalf("register status %d: %s", w.Code, w.Body.String())
	}

	var count int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM device_tokens WHERE token = $1`, "handler-tok-1").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected the device to be registered, got count %d", count)
	}

	req = httptest.NewRequest("DELETE", "/devices/handler-tok-1", nil)
	req = req.WithContext(types.ToContext(req.Context(), identity))
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("token", "handler-tok-1")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	w = httptest.NewRecorder()
	h.Unregister(w, req)
	if w.Code != 200 {
		t.Fatalf("unregister status %d: %s", w.Code, w.Body.String())
	}
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM device_tokens WHERE token = $1`, "handler-tok-1").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("expected the device to be removed after unregister")
	}
}
