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

func authCtx(userID uuid.UUID) context.Context {
	return types.ToContext(context.Background(), &types.RequestContext{
		Identity: &types.Identity{UserID: userID, OrganizationID: userID},
	})
}

func newTestHandler(members map[string]bool) (*Handler, *fakeAudit, uuid.UUID, uuid.UUID, uuid.UUID) {
	src := mustUUID()
	tgt := mustUUID()
	actor := mustUUID()
	if members == nil {
		members = map[string]bool{
			actor.String() + ":" + src.String(): true,
			actor.String() + ":" + tgt.String(): true,
		}
	}
	audit := &fakeAudit{}
	fm := &fakeMemory{}
	svc, _ := setupService(members, fm, &fakeEnforcer{allowed: map[string]struct{}{}}, audit)
	h := NewHandler(svc)
	return h, audit, src, tgt, actor
}

func TestHandlerRequestConfirmRetrieveFlow(t *testing.T) {
	src := mustUUID()
	tgt := mustUUID()
	actor := mustUUID()
	members := map[string]bool{
		actor.String() + ":" + src.String(): true,
		actor.String() + ":" + tgt.String(): true,
	}
	fm := &fakeMemory{}
	// add org memory for retrieve
	audit := &fakeAudit{}
	svc, _ := setupService(members, fm, &fakeEnforcer{allowed: map[string]struct{}{}}, audit)
	h := NewHandler(svc)

	r := chi.NewRouter()
	h.RegisterRoutes(r)

	// POST /request 202
	body, _ := json.Marshal(map[string]string{
		"source_workspace_id": src.String(),
		"target_workspace_id": tgt.String(),
		"reason":              "acme meeting",
	})
	req := httptest.NewRequest(http.MethodPost, "/request", bytes.NewReader(body))
	req = req.WithContext(authCtx(actor))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusAccepted {
		t.Fatalf("request want 202 got %d body %s", w.Code, w.Body.String())
	}
	var br BridgeRequest
	decodeResponseData(t, w.Body.Bytes(), &br)
	if br.Status != StatusPending {
		t.Fatalf("want pending got %s", br.Status)
	}

	// retrieve without consent -> 403
	req2 := httptest.NewRequest(http.MethodPost, "/"+br.ID.String()+"/retrieve", bytes.NewReader([]byte(`{"query":"acme"}`)))
	req2 = req2.WithContext(authCtx(actor))
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusForbidden {
		t.Fatalf("retrieve without consent want 403 got %d %s", w2.Code, w2.Body.String())
	}

	// confirm -> 200
	req3 := httptest.NewRequest(http.MethodPost, "/"+br.ID.String()+"/confirm", nil)
	req3 = req3.WithContext(authCtx(actor))
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)
	if w3.Code != http.StatusOK {
		t.Fatalf("confirm want 200 got %d %s", w3.Code, w3.Body.String())
	}

	// retrieve after consent -> 200 (maybe 0 results)
	req4 := httptest.NewRequest(http.MethodPost, "/"+br.ID.String()+"/retrieve", bytes.NewReader([]byte(`{"query":"acme"}`)))
	req4 = req4.WithContext(authCtx(actor))
	w4 := httptest.NewRecorder()
	r.ServeHTTP(w4, req4)
	if w4.Code != http.StatusOK {
		t.Fatalf("retrieve after consent want 200 got %d %s", w4.Code, w4.Body.String())
	}
}

func TestHandlerRequestForbiddenWhenNotMember(t *testing.T) {
	src := mustUUID()
	tgt := mustUUID()
	actor := mustUUID()
	// only source member
	members := map[string]bool{actor.String() + ":" + src.String(): true}
	svc, _ := setupService(members, nil, nil, nil)
	h := NewHandler(svc)
	r := chi.NewRouter()
	h.RegisterRoutes(r)
	body, _ := json.Marshal(map[string]string{
		"source_workspace_id": src.String(),
		"target_workspace_id": tgt.String(),
	})
	req := httptest.NewRequest(http.MethodPost, "/request", bytes.NewReader(body))
	req = req.WithContext(authCtx(actor))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("want 403 got %d", w.Code)
	}
}

func TestHandlerDetect(t *testing.T) {
	svc, _ := setupService(map[string]bool{}, nil, nil, nil)
	h := NewHandler(svc)
	r := chi.NewRouter()
	h.RegisterRoutes(r)
	body, _ := json.Marshal(map[string]string{"content": "meeting with Acme investor"})
	req := httptest.NewRequest(http.MethodPost, "/detect", bytes.NewReader(body))
	req = req.WithContext(authCtx(mustUUID()))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("detect want 200 got %d", w.Code)
	}
	var resp map[string]any
	decodeResponseData(t, w.Body.Bytes(), &resp)
	if resp["found"] != true {
		t.Fatalf("want found true, got %v", resp)
	}
}

func decodeResponseData(t *testing.T, body []byte, out any) {
	t.Helper()
	var env struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
		Error   any             `json:"error"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("unmarshal envelope: %v body %s", err, string(body))
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		t.Fatalf("unmarshal data: %v", err)
	}
}
