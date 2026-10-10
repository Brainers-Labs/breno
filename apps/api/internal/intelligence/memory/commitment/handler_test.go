package commitment

import (
	"context"
	"time"

	"bytes"
	"company-brain/api/internal/intelligence/memory/domain"
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

func TestHandlerDetect(t *testing.T) {
	h := NewHandler(nil, nil)
	body, _ := json.Marshal(map[string]string{"text": "I'll send you the proposal tomorrow"})
	req := httptest.NewRequest("POST", "/commitments/detect", bytes.NewReader(body))
	w := httptest.NewRecorder()
	h.Detect(w, req)
	if w.Code != 200 {
		t.Fatalf("detect status %d", w.Code)
	}
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	// response.JSON wraps as {success:true, data:{...}}
	data, _ := resp["data"].(map[string]any)
	if data["detected"] != true {
		t.Fatalf("expected detected true got %v body %s", data["detected"], w.Body.String())
	}
}

func TestHandlerDue_Unauthorized(t *testing.T) {
	h := NewHandler(newFakeEngine(), nil)
	req := httptest.NewRequest("GET", "/commitments/due?horizon=24h", nil)
	// no identity → 401
	w := httptest.NewRecorder()
	h.Due(w, req)
	if w.Code != 401 {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestHandlerDue_Success(t *testing.T) {
	eng := newFakeEngine()
	ws := uuid.New()
	actor := uuid.New()
	h := NewHandler(eng, nil)
	req := httptest.NewRequest("GET", "/commitments/due?horizon=24h", nil)
	req = req.WithContext(types.ToContext(req.Context(), &types.RequestContext{
		Identity: &types.Identity{UserID: actor, OrganizationID: ws},
	}))
	w := httptest.NewRecorder()
	h.Due(w, req)
	if w.Code != 200 {
		t.Fatalf("due status %d body %s", w.Code, w.Body.String())
	}
}

func TestHandlerUpdateStatus(t *testing.T) {
	eng := newFakeEngine()
	ws := uuid.New()
	actor := uuid.New()
	h := NewHandler(eng, nil)
	env := domain.Envelope{WorkspaceID: ws, OwnerID: &actor, Sensitivity: "internal", Scope: "workspace"}
	id, err := StoreCommitment(context.Background(), eng, env, "Send the deck", DueFrame{}, domain.Provenance{})
	if err != nil {
		t.Fatal(err)
	}
	identity := &types.RequestContext{Identity: &types.Identity{UserID: actor, OrganizationID: ws}}

	patch := func(id, body string) (*httptest.ResponseRecorder, map[string]any) {
		req := httptest.NewRequest("PATCH", "/commitments/"+id+"/status", bytes.NewBufferString(body))
		req = req.WithContext(types.ToContext(req.Context(), identity))
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add("id", id)
		req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
		w := httptest.NewRecorder()
		h.UpdateStatus(w, req)
		var resp map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &resp)
		data, _ := resp["data"].(map[string]any)
		return w, data
	}

	// A bare PATCH (no body/status) marks done — the pre-existing default.
	w, data := patch(id, `{}`)
	if w.Code != 200 || data["status"] != StatusDone {
		t.Fatalf("bare patch: %d %v", w.Code, data)
	}

	// PATCH {"due": ...} alone snoozes: pending, not done, new due date —
	// never leaves it marked done with a future due, which would just hide
	// a "completed" item that still has a deadline.
	future := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	w, data = patch(id, `{"due":"`+future+`"}`)
	if w.Code != 200 || data["status"] != StatusPending {
		t.Fatalf("snooze: %d %v", w.Code, data)
	}
	records, _ := eng.Recall(context.Background(), ws, domain.LayerLongTerm, Prefix+id)
	cv, _ := parseCommitmentValue(records[0].Value)
	if cv.Status != StatusPending || cv.Due == nil {
		t.Fatalf("stored after snooze: status=%q due=%v", cv.Status, cv.Due)
	}

	// A due date in the past is refused rather than silently accepted.
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	w, _ = patch(id, `{"due":"`+past+`"}`)
	if w.Code != 400 {
		t.Fatalf("past due: status %d body %s", w.Code, w.Body.String())
	}

	// An explicit status is always honored, due or not.
	w, data = patch(id, `{"status":"done","due":"`+future+`"}`)
	if w.Code != 200 || data["status"] != StatusDone {
		t.Fatalf("explicit status with due: %d %v", w.Code, data)
	}
}

func TestHandlerUpdateStatus_Unauthorized(t *testing.T) {
	h := NewHandler(newFakeEngine(), nil)
	req := httptest.NewRequest("PATCH", "/commitments/x/status", bytes.NewBufferString(`{}`))
	w := httptest.NewRecorder()
	h.UpdateStatus(w, req)
	if w.Code != 401 {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}
