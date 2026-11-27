package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"company-brain/api/internal/harness"
	"company-brain/api/internal/infrastructure/database/postgres/postgrestest"
	"company-brain/api/internal/shared/types"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestHarnessHandler_ListGetEventsAndErrors(t *testing.T) {
	pool := postgrestest.Pool(t)
	ctx := context.Background()
	orgID := uuid.New()
	userID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'Harness test')`, orgID); err != nil {
		t.Fatal(err)
	}

	store := harness.NewPGStore(pool)
	s := &harness.Session{
		ID:             uuid.New(),
		OrgID:          orgID,
		Harness:        "opencode",
		HarnessVersion: "2.3.0",
		Status:         harness.StatusQueued,
		Task:           "test task",
	}
	if err := store.CreateSession(ctx, s); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AppendEvent(ctx, orgID, s.ID, harness.EventSessionStatus, json.RawMessage(`{"status":"queued"}`)); err != nil {
		t.Fatal(err)
	}

	h := NewHarnessHandler(store, nil, slog.Default())
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rc := &types.RequestContext{Identity: &types.Identity{
				UserID: userID, OrganizationID: orgID,
				Roles: []types.Role{{Name: "member"}},
			}}
			next.ServeHTTP(w, r.WithContext(types.ToContext(r.Context(), rc)))
		})
	})
	r.Route("/harness", h.RegisterRoutes)

	do := func(method, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		return rec
	}

	if rec := do(http.MethodGet, "/harness/"); rec.Code != http.StatusOK {
		t.Fatalf("list status = %d: %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/harness/"+s.ID.String()); rec.Code != http.StatusOK {
		t.Fatalf("get status = %d: %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/harness/"+s.ID.String()+"/events"); rec.Code != http.StatusOK {
		t.Fatalf("events status = %d: %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/harness/not-a-uuid"); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid id status = %d", rec.Code)
	}
	if rec := do(http.MethodGet, "/harness/"+uuid.NewString()); rec.Code != http.StatusNotFound {
		t.Fatalf("missing id status = %d", rec.Code)
	}

	// No launcher: Start/Cancel must fail honestly, not pretend.
	body := `{"task":"x"}`
	req := httptest.NewRequest(http.MethodPost, "/harness/", strings.NewReader(body))
	req = req.WithContext(types.ToContext(req.Context(), &types.RequestContext{Identity: &types.Identity{
		UserID: userID, OrganizationID: orgID, Roles: []types.Role{{Name: "member"}},
	}}))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("start without runtime status = %d: %s", rec.Code, rec.Body)
	}

	if rec := do(http.MethodPost, "/harness/"+s.ID.String()+"/cancel"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("cancel without runtime status = %d: %s", rec.Code, rec.Body)
	}

	// A request without identity is unauthorized.
	noAuth := chi.NewRouter()
	noAuth.Route("/harness", h.RegisterRoutes)
	rec = httptest.NewRecorder()
	noAuth.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/harness/", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d", rec.Code)
	}
}
