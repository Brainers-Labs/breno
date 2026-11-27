package approvals

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"company-brain/api/internal/governance/actionpolicy"
	"company-brain/api/internal/shared/types"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func approvalsHandlerRouter(t *testing.T, h *Handler, org, user uuid.UUID, role string) http.Handler {
	t.Helper()
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rc := &types.RequestContext{Identity: &types.Identity{
				UserID: user, OrganizationID: org, Roles: []types.Role{{Name: role}},
			}}
			next.ServeHTTP(w, r.WithContext(types.ToContext(r.Context(), rc)))
		})
	})
	r.Route("/approvals", h.RegisterRoutes)
	return r
}

func TestApprovalsHandler_InboxDecideAndErrors(t *testing.T) {
	f := newFixture()
	requester, admin := uuid.New(), uuid.New()
	first := f.request(t, requester, agentDecision(t, actionpolicy.RiskHigh))
	second := f.request(t, requester, agentDecision(t, actionpolicy.RiskHigh))

	h := NewHandler(f.svc)
	r := approvalsHandlerRouter(t, h, f.org, admin, "admin")

	do := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		var rd *strings.Reader
		if body == "" {
			rd = strings.NewReader("")
		} else {
			rd = strings.NewReader(body)
		}
		r.ServeHTTP(rec, httptest.NewRequest(method, path, rd))
		return rec
	}

	// List returns both pending approvals.
	rec := do(http.MethodGet, "/approvals?status=pending", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d: %s", rec.Code, rec.Body)
	}
	var listEnv struct {
		Data []View `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listEnv); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	list := listEnv.Data
	if len(list) != 2 {
		t.Fatalf("list length = %d, want 2", len(list))
	}

	// Get exposes can_decide for an eligible admin.
	rec = do(http.MethodGet, "/approvals/"+first.ID.String(), "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d: %s", rec.Code, rec.Body)
	}
	var viewEnv struct {
		Data View `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &viewEnv); err != nil {
		t.Fatal(err)
	}
	view := viewEnv.Data
	if !view.CanDecide || view.Approval.Status != StatusPending {
		t.Fatalf("view = %+v", view)
	}

	// Approve one, reject the other.
	if rec := do(http.MethodPost, "/approvals/"+first.ID.String()+"/approve", `{"note":"ok"}`); rec.Code != http.StatusOK {
		t.Fatalf("approve status = %d: %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPost, "/approvals/"+second.ID.String()+"/reject", `{"note":"no"}`); rec.Code != http.StatusOK {
		t.Fatalf("reject status = %d: %s", rec.Code, rec.Body)
	}
	if a, err := f.svc.Get(context.Background(), f.org, first.ID); err != nil || a.Status != StatusApproved {
		t.Fatalf("first status = %+v err=%v", a, err)
	}
	if a, err := f.svc.Get(context.Background(), f.org, second.ID); err != nil || a.Status != StatusRejected {
		t.Fatalf("second status = %+v err=%v", a, err)
	}

	// Invalid id and unknown id.
	if rec := do(http.MethodGet, "/approvals/not-a-uuid", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid id status = %d", rec.Code)
	}
	if rec := do(http.MethodGet, "/approvals/"+uuid.NewString(), ""); rec.Code != http.StatusNotFound {
		t.Fatalf("missing id status = %d", rec.Code)
	}

	// A viewer cannot decide.
	viewer := approvalsHandlerRouter(t, h, f.org, uuid.New(), "viewer")
	pending := f.request(t, requester, agentDecision(t, actionpolicy.RiskHigh))
	rec = httptest.NewRecorder()
	viewer.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/approvals/"+pending.ID.String()+"/approve", strings.NewReader("")))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("viewer approve status = %d: %s", rec.Code, rec.Body)
	}

	// No identity is unauthorized.
	plain := chi.NewRouter()
	plain.Route("/approvals", h.RegisterRoutes)
	rec = httptest.NewRecorder()
	plain.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/approvals", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d", rec.Code)
	}
}
