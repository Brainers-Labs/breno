package commitment

import (
	"bytes"
	"encoding/json"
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
